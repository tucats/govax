package edt

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/edt/buffer"
)

// This file is line mode's commands that copy, move, and delete lines
// (the manual's Part III, and testdata/edt167's N01, N02, C01, C02, M01,
// D01, P01, and X02): COPY, MOVE, DELETE, REPLACE, and /QUERY, which asks
// of each line whether to take it.
//
// Lines put in a new place are numbered there as INSERT numbers them
// (buffer.Numbering). Each command says how many lines it took:
//
//	1 line copied
//	3 lines moved
//	1 line copied 3 times
//	No lines deleted

// The reasons COPY, MOVE, DELETE, and REPLACE are refused.
const (
	// errRange is a COPY or MOVE with no TO (C01's COPY 9, M01's MOVE),
	// the caret where the TO should be.
	errRange = "Error in range specification"

	// errAnswer is /QUERY's complaint at an answer it can't take, an empty
	// one, or Ctrl/Z (C02).
	errAnswer = "Please answer Y(es), N(o), Q(uit), or A(ll)"
)

// queryPrompt is /QUERY's prompt, after its CR (C02).
const queryPrompt = "?"

// report is a command's count of lines: "1 line copied", "3 lines
// moved", "No lines deleted".
func report(n int, verb string) string {
	switch n {
	case 0:
		return "No lines " + verb
	case 1:
		return "1 line " + verb
	}

	return fmt.Sprintf("%d lines %s", n, verb)
}

// sourceRange reads a command's buffer and range, [=buffer] [range]: the
// current line with neither (noRange), the whole buffer with a buffer and
// no range.
func (s *session) sourceRange(sc *scanner) (r lineList, noRange bool, err *cmdError) {
	named, err := s.bufferSpec(sc)
	if err != nil {
		return lineList{}, false, err
	}

	b := s.buffers.Current()
	if named != nil {
		b = named
	}

	r, given, err := s.rangeSpec(sc, b)
	if err != nil {
		return lineList{}, false, err
	}

	switch {
	case given:
	case named != nil:
		r = lineList{buf: b, lines: spanOf(0, b.Len())}
	default:
		r = lineList{buf: b, lines: []int{b.Current()}, first: b.Current()}
		noRange = true
	}

	return r, noRange, nil
}

// bareNotFound is err, a string not found said alone, with no line shown,
// as COPY says it (C01's COPY "zzz" TO 3).
func bareNotFound(err *cmdError) *cmdError {
	if err != nil && err.msg == errNotFound {
		return &cmdError{msg: errNotFound, bare: true}
	}

	return err
}

// target reads COPY's and MOVE's TO and where it names: the buffer and
// the index the lines go before, a range's first line (C01's TO 4 THRU 5
// is TO 4), a buffer's current line with no range (TO =OTHER), the
// current buffer's with neither (COPY 9 TO). With no TO, "Error in range
// specification", the caret where it should be.
func (s *session) target(sc *scanner) (*buffer.Buffer, int, *cmdError) {
	sc.blanks()
	at := sc.pos

	// TO is a whole word (unconfirmed: whether it may be shortened).
	if w, ok := sc.commandWord(); !ok || w != "TO" {
		return nil, 0, &cmdError{msg: errRange, pos: at}
	}

	named, err := s.bufferSpec(sc)
	if err != nil {
		return nil, 0, err
	}

	b := s.buffers.Current()
	if named != nil {
		b = named
	}

	r, given, err := s.rangeSpec(sc, b)
	if err != nil {
		return nil, 0, bareNotFound(err)
	}

	if given {
		return r.buf, r.first, nil
	}

	return b, b.Current(), nil
}

// answer is a reply to /QUERY's prompt.
type answer int

const (
	answerYes answer = iota
	answerNo
	answerAll
	answerQuit
	answerNone // not an answer EDT takes
)

// parseAnswer reads a reply to /QUERY: Y, YES, N, A, Q in either case
// (C02). That any shortening of YES, NO, ALL, and QUIT is taken is
// unconfirmed; the probe tried only the first letters and YES.
func parseAnswer(text string) answer {
	w := strings.ToUpper(strings.TrimSpace(text))
	if w == "" {
		return answerNone
	}

	for _, a := range []struct {
		name string
		ans  answer
	}{{"YES", answerYes}, {"NO", answerNo}, {"ALL", answerAll}, {"QUIT", answerQuit}} {
		if strings.HasPrefix(a.name, w) {
			return a.ans
		}
	}

	return answerNone
}

// ask reads an answer to /QUERY's "?": Y, N, A, or Q. Any other answer,
// an empty line, or Ctrl/Z is "Please answer Y(es), N(o), Q(uit), or
// A(ll)" and the "?" again (C02). stopped says EDT was ended meanwhile (a
// Ctrl/Y and not CONTINUE).
func (s *session) ask() (ans answer, stopped bool) {
	for {
		in := s.read(queryPrompt)

		ans = answerNone

		switch in.Kind {
		case InputStopped:
			return answerNone, true
		case InputLine:
			ans = parseAnswer(in.Text)
		case InputEnd:
			// A procedure's end is Q's (unconfirmed), lest the asking
			// never end.
			if !s.term.Interactive() {
				ans = answerQuit
			}
		}

		if ans != answerNone {
			return ans, false
		}

		s.write(errAnswer + "\n")
	}
}

// query is /QUERY for COPY, MOVE, and DELETE: each of b's lines shown and
// asked of, the lines answered Y (and with A, the rest) kept. Q ends the
// asking, keeping what was kept.
func (s *session) query(b *buffer.Buffer, lines []int) (kept []int, stopped bool) {
	for n, i := range lines {
		s.showLine(b, i, 0)

		ans, stop := s.ask()
		if stop {
			return nil, true
		}

		switch ans {
		case answerYes:
			kept = append(kept, i)
		case answerAll:
			return append(kept, lines[n:]...), false
		case answerQuit:
			return kept, false
		}
	}

	return kept, false
}

// copyCommand is COPY [=b1] [r1] TO [=b2] [r2] [/QUERY] [/DUPLICATE:n].
func (s *session) copyCommand(sc *scanner) (bool, *cmdError) {
	return s.transfer(sc, false)
}

// moveCommand is MOVE [=b1] [r1] TO [=b2] [r2] [/QUERY].
func (s *session) moveCommand(sc *scanner) (bool, *cmdError) {
	return s.transfer(sc, true)
}

// transfer is COPY and MOVE: the range's lines (the current line with
// none, a buffer's lines with a buffer alone) put before the target's
// line, numbered there, and the target's line made the current line in
// its buffer, which becomes the current buffer (C01: [EOB] after TO END).
// A number naming no line, or a range running backwards, is no lines
// (C01's COPY 99 TO 3, M01's MOVE 2 THRU 4 TO 3 with no 2 or 3). MOVE into
// its own range, or to the line after it, changes nothing but still
// reports, the current line the one after the range (X02). COPY's
// /DUPLICATE:n puts n copies, its report "1 line copied 3 times", or "No
// times" for 0 (and /DUPLICATE with no value).
func (s *session) transfer(sc *scanner, move bool) (bool, *cmdError) {
	r, _, err := s.sourceRange(sc)
	if err != nil {
		return false, bareNotFound(err)
	}

	dst, at, err := s.target(sc)
	if err != nil {
		return false, err
	}

	names := []string{"QUERY"}
	if !move {
		names = append(names, "DUPLICATE")
	}

	quals, err := qualifiers(sc, names...)
	if err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	asking, dup, dupGiven := false, 1, false

	for _, q := range quals {
		switch q.name {
		case "QUERY":
			asking = true
		case "DUPLICATE":
			dupGiven, dup = true, 0
			if len(q.values) > 0 {
				dup = q.values[0]
			}
		}
	}

	src := s.buffers.Keep(r.buf)
	dst = s.buffers.Keep(dst)

	lines := r.existing()
	if asking && len(lines) > 0 {
		var stopped bool

		if lines, stopped = s.query(src, lines); stopped {
			return true, nil
		}
	}

	texts := make([]string, 0, len(lines))

	for _, i := range lines {
		l, _ := src.Line(i)
		texts = append(texts, l.Text)
	}

	verb := "copied"

	switch {
	case move:
		verb = "moved"
		at = s.moveLines(src, lines, texts, dst, at)

	default:
		all := make([]string, 0, len(texts)*max(dup, 0))
		for range dup {
			all = append(all, texts...)
		}

		at = dst.Insert(at, all) + len(all)
	}

	s.selectBuffer(dst).SetCurrent(at)

	msg := report(len(lines), verb)

	if dupGiven && dup != 1 && len(lines) > 0 {
		if dup == 0 {
			msg += " No times"
		} else {
			msg += fmt.Sprintf(" %d times", dup)
		}
	}

	s.write(msg + "\n")

	return false, nil
}

// moveLines moves src's lines (whose texts are texts) before line at of
// dst, and returns the index the target's line has after the move. Into
// the lines' own span, or to the line after it, nothing moves (X02).
func (s *session) moveLines(src *buffer.Buffer, lines []int, texts []string, dst *buffer.Buffer, at int) int {
	if len(lines) == 0 {
		return at
	}

	if dst == src {
		first, last := lines[0], lines[0]
		for _, i := range lines {
			first, last = min(first, i), max(last, i)
		}

		if at >= first && at <= last+1 {
			return last + 1
		}

		for _, i := range lines {
			if i < at {
				at--
			}
		}
	}

	src.DeleteLines(lines)

	return dst.Insert(at, texts) + len(texts)
}

// deleteCommand is DELETE [=buffer] [range] [/QUERY]: the lines removed,
// the count said, and the line after the range shown and made current
// (D01), in the range's buffer, which becomes current. With no lines
// removed, the range's first line ([EOB] for END). DELETE with no range
// at [EOB] says "1 line deleted" and removes nothing, as on VMS.
func (s *session) deleteCommand(sc *scanner) (bool, *cmdError) {
	r, noRange, err := s.sourceRange(sc)
	if err != nil {
		return false, err
	}

	quals, err := qualifiers(sc, "QUERY")
	if err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	b, after, n, stopped := s.removeRange(r, len(quals) > 0)
	if stopped {
		return true, nil
	}

	if noRange && n == 0 {
		n = 1
	}

	s.write(report(n, "deleted") + "\n")
	s.showLine(b, after, 0)

	return false, nil
}

// removeRange removes r's lines (those answered Y, asking), r's buffer
// made the current buffer and the line after the range its current line
// (with no lines to remove, the range's first line). It reports the
// buffer, that line, and how many lines went.
func (s *session) removeRange(r lineList, asking bool) (*buffer.Buffer, int, int, bool) {
	b := s.selectBuffer(r.buf)

	lines := r.existing()

	after := r.first
	for _, i := range lines {
		after = max(after, i+1)
	}

	if len(lines) == 0 {
		after = r.first
	}

	if asking && len(lines) > 0 {
		var stopped bool

		if lines, stopped = s.query(b, lines); stopped {
			return b, 0, 0, true
		}
	}

	after -= len(b.DeleteLines(lines))
	b.SetCurrent(after)

	return b, b.Current(), len(lines), false
}

// replaceCommand is REPLACE [=buffer] [range] [;text]: DELETE's lines
// removed and said, then lines put in their place, numbered as INSERT's:
// the text after the ";", or those the insert state reads; then the line
// after shown (P01). With no lines removed it says "No lines deleted",
// the range's first line made current, and the text after the ";" is the
// next command (REPLACE END;at the end is
// "Unrecognized command" at "at"), as on VMS. REPLACE takes no
// qualifiers.
func (s *session) replaceCommand(sc *scanner) (bool, *cmdError) {
	if _, err := qualifiers(sc); err != nil {
		return false, err
	}

	r, _, err := s.sourceRange(sc)
	if err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	b, after, n, _ := s.removeRange(r, false)
	s.write(report(n, "deleted") + "\n")

	// Nothing deleted: the range's first line is current (P01's [EOB]
	// after REPLACE END), and what follows the ";" is a command.
	if n == 0 {
		return false, nil
	}

	var texts []string

	if sc.peek() == ';' {
		texts = []string{sc.text[sc.pos+1:]}
		sc.pos = len(sc.text)
	} else {
		var stopped bool

		if texts, stopped = s.insertState(); stopped {
			return true, nil
		}
	}

	b.Insert(after, texts)
	s.showLine(b, b.Current(), 0)

	return false, nil
}
