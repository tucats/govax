package edt

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/edt/buffer"
)

// This file is line mode's commands for buffers (the manual's Part III,
// and testdata/edt167's B01, B02, and F01): FIND, CLEAR, and SHOW BUFFER.
// A buffer is named by =name or BUFFER name in any command (bufferSpec);
// naming one makes it, once the command has been read whole.

// findCommand is FIND [=buffer] [range]: the range's first line made the
// current line, in the range's buffer, nothing shown. A buffer with no
// range goes to its first line, FIND =MAIN . to the line that was current
// there; FIND alone does nothing. A string not found is "String was not
// found" alone, the current line unchanged and not shown. FIND takes no
// qualifiers (F01).
func (s *session) findCommand(sc *scanner) (bool, *cmdError) {
	named, err := s.bufferSpec(sc)
	if err != nil {
		return false, err
	}

	b := s.buffers.Current()
	if named != nil {
		b = named
	}

	r, given, err := s.rangeSpec(sc, b)
	if err != nil {
		if err.msg == errNotFound {
			err = &cmdError{msg: errNotFound, bare: true}
		}

		return false, err
	}

	if _, err := qualifiers(sc); err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	first := 0

	switch {
	case given:
		b, first = r.buf, r.first
	case named == nil:
		return false, nil
	}

	// FIND naming a buffer is a change of buffer even to the current one:
	// LAST is then that buffer's line (testdata/edt167c's X03: FIND =MAIN
	// from MAIN, then TYPE LAST, is MAIN's first line).
	if named != nil {
		s.previous = s.buffers.Current().Name()
	}

	b = s.selectBuffer(b)
	b.SetCurrent(first)

	// The next search from here begins after the string found here.
	if f := s.found; f.buf == b && f.line == b.Current() {
		s.match = f
	}

	return false, nil
}

// clearCommand is CLEAR name: the buffer taken out of the session, or,
// for MAIN and PASTE, emptied (MAIN's input too). Clearing the current
// buffer leaves MAIN current at the line that was current there. A name
// with no buffer is silently nothing. The name is bare: =PASTE is
// "Invalid buffer name", BUFFER PASTE the name BUFFER and then
// "Unexpected characters" (B02).
func (s *session) clearCommand(sc *scanner) (bool, *cmdError) {
	sc.blanks()

	name, err := bufferName(sc)
	if err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	s.buffers.Remove(name)

	// CLEAR of a macro's buffer deletes the macro (M03, M04). MAIN and
	// PASTE are emptied instead, and a macro of that name stays, doing
	// nothing (testdata/edt172's P09: PASTE after CLEAR PASTE said
	// nothing).
	if s.buffers.Get(name) == nil {
		s.forgetMacro(name)
	}

	// LAST can't name a buffer that is gone: it is then the current line
	// (unconfirmed).
	if s.buffers.Get(s.previous) == nil {
		s.previous = ""
	}

	return false, nil
}

// bufferColumns is the stop SHOW BUFFER's columns are padded to.
const bufferColumns = 8

// buffersShown is SHOW BUFFER's text: a row for each buffer, the newest first and
// MAIN and PASTE last, each "=" for the current one (else a blank), the
// name, and its count of lines, each padded to the next multiple of eight
// columns, then "lines". An empty buffer's count is "No"; MAIN's, while
// its input isn't all read, is the lines read so far with a "*" (B01):
//
//	=NOTES  2       lines
//	 MAIN   4*      lines
//	 PASTE  No      lines
func (s *session) buffersShown() string {
	all := s.buffers.All()

	var order []*buffer.Buffer

	for i := len(all) - 1; i >= 0; i-- {
		if n := all[i].Name(); n != buffer.Main && n != buffer.Paste {
			order = append(order, all[i])
		}
	}

	order = append(order, s.buffers.Get(buffer.Main), s.buffers.Get(buffer.Paste))

	cur := s.buffers.Current()

	var out strings.Builder

	for _, b := range order {
		mark := " "
		if b == cur {
			mark = "="
		}

		count := strconv.Itoa(b.Read())

		switch {
		case !b.Complete():
			count += "*"
		case b.Read() == 0:
			count = "No"
		}

		out.WriteString(padColumns(mark+b.Name()) + padColumns(count) + "lines\n")
	}

	return out.String()
}

// padColumns is text with blanks to the next multiple of bufferColumns
// past it, at least one.
func padColumns(text string) string {
	return text + strings.Repeat(" ", bufferColumns-len(text)%bufferColumns)
}
