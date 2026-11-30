package source

import (
	"strings"

	"github.com/tucats/govax/internal/pli/diag"
)

// Read reads a compilation's source files, the first the PLI command named
// and any joined to it by +, into one Text, reporting problems to messages.
// opener reads %INCLUDE files; with a nil opener, a %INCLUDE of a file is
// fatal.
//
// After a fatal message (an %INCLUDE file that can't be read, or nesting
// too deep) reading stops, and the Text holds what was read before it.
func Read(files []*File, opener Opener, messages *diag.List) *Text {
	r := &reader{opener: opener, messages: messages, text: &Text{}}

	for _, f := range files {
		if r.stopped {
			break
		}

		f.Depth, f.From = 0, nil
		r.readFile(f)
	}

	return r.text
}

// reader is one reading of a compilation.
type reader struct {
	opener   Opener
	messages *diag.List
	text     *Text

	// stopped is set by a fatal message: nothing more is read.
	stopped bool
}

// cell is one character of a file, with where it came from. A file is read
// as one sequence of cells, each line's characters followed by a newline
// cell, so that a comment, a string, or a %INCLUDE statement can be
// scanned across lines as easily as within one.
type cell struct {
	c   byte
	pos Pos
}

// frame is a file being read: its cells, and how many of its lines have
// been added to the Text's Lines.
type frame struct {
	file    *File
	cells   []cell
	lines   []*Line
	reached int
}

// newFrame makes a file's cells.
func newFrame(f *File) *frame {
	fr := &frame{file: f}

	for n, text := range f.Lines {
		line := &Line{File: f, Number: n + 1, Text: text}
		fr.lines = append(fr.lines, line)

		for i := 0; i < len(text); i++ {
			fr.cells = append(fr.cells, cell{text[i], Pos{line, i + 1}})
		}

		fr.cells = append(fr.cells, cell{'\n', Pos{line, len(text) + 1}})
	}

	return fr
}

// at is the character at index i, or 0 past the end, so a scan can look
// ahead without checking the length.
func (fr *frame) at(i int) byte {
	if i < len(fr.cells) {
		return fr.cells[i].c
	}

	return 0
}

// readFile reads one file into the Text.
func (r *reader) readFile(f *File) {
	fr := newFrame(f)
	i := 0

	for i < len(fr.cells) && !r.stopped {
		r.reach(fr, i)

		switch c := fr.cells[i].c; {
		case c == '/' && fr.at(i+1) == '*':
			i = r.comment(fr, i)

		case c == '\'':
			i = r.str(fr, i)

		case c == '%':
			i = r.percent(fr, i)

		default:
			r.emit(c, fr.cells[i].pos)
			i++
		}
	}

	// Every line is listed, even after a fatal message, so the lines up to
	// the problem are all in the MACRO file's comments.
	r.reach(fr, len(fr.cells)-1)
}

// reach adds to the Text's Lines every line of the file up to and including
// the line of the cell at index i that isn't there yet. The main loop calls
// it at each cell it reaches, and %INCLUDE before reading the file it names,
// so the lines are in the order read.
func (r *reader) reach(fr *frame, i int) {
	if i < 0 || i >= len(fr.cells) {
		return
	}

	last := fr.cells[i].pos.Line.Number

	for fr.reached < last {
		r.text.Lines = append(r.text.Lines, fr.lines[fr.reached])
		fr.reached++
	}
}

// emit adds one character to the Text.
func (r *reader) emit(c byte, pos Pos) {
	r.text.Chars = append(r.text.Chars, c)
	r.text.Pos = append(r.text.Pos, pos)
}

// commentEnd is the index just past the */ closing the comment whose /* is
// at index i, and false if the file ends first. Comments don't nest: a /*
// inside one is only text.
func (fr *frame) commentEnd(i int) (int, bool) {
	for j := i + 2; j < len(fr.cells); j++ {
		if fr.cells[j].c == '*' && fr.at(j+1) == '/' {
			return j + 2, true
		}
	}

	return len(fr.cells), false
}

// comment takes out the comment whose /* is at index i, leaving one blank in
// its place, and returns the index after it.
func (r *reader) comment(fr *frame, i int) int {
	r.emit(' ', fr.cells[i].pos)

	end, ok := fr.commentEnd(i)
	if !ok {
		r.messages.Report("UNCLOSEDCOMMENT", fr.cells[i].pos.Diag(), fr.file.Spec)
	}

	return end
}

// stringEnd is the index just past the apostrophe closing the string
// constant whose opening apostrophe is at index i, and false if the file
// ends first. Two apostrophes together inside a string are one apostrophe
// of its value, not its end.
func (fr *frame) stringEnd(i int) (int, bool) {
	for j := i + 1; j < len(fr.cells); j++ {
		if fr.cells[j].c != '\'' {
			continue
		}

		if fr.at(j+1) == '\'' {
			j++

			continue
		}

		return j + 1, true
	}

	return len(fr.cells), false
}

// str copies the string constant whose opening apostrophe is at index i into
// the Text, apostrophes and all (the lexer decides what it means), and
// returns the index after it. Line ends inside it are dropped (doc.go).
func (r *reader) str(fr *frame, i int) int {
	end, ok := fr.stringEnd(i)

	for j := i; j < end; j++ {
		if fr.cells[j].c != '\n' {
			r.emit(fr.cells[j].c, fr.cells[j].pos)
		}
	}

	if !ok {
		// Close the string at the file's end, so the passes after this one
		// see a whole token and report nothing more about it.
		r.messages.Report("UNCLOSEDSTRING", fr.cells[i].pos.Diag(), fr.file.Spec)
		r.emit('\'', fr.cells[end-1].pos)
	}

	return end
}

// isBlank reports whether c separates tokens as a blank does: a blank, a
// tab, a line end, or a form feed (which a listing reads as a new page).
func isBlank(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\f', '\v', '\r':
		return true
	}

	return false
}

// isNameStart and isNameChar are the characters a PL/I identifier starts
// with and goes on with (the 1983 manual's 7.2.3): letters, digits after
// the first, the dollar sign, and the underscore.
func isNameStart(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '$' || c == '_'
}

func isNameChar(c byte) bool {
	return isNameStart(c) || c >= '0' && c <= '9'
}

// name is the identifier starting at index i, and the index after it; ""
// if there is none.
func (fr *frame) name(i int) (string, int) {
	if !isNameStart(fr.at(i)) {
		return "", i
	}

	var b strings.Builder

	for isNameChar(fr.at(i)) {
		b.WriteByte(fr.cells[i].c)
		i++
	}

	return b.String(), i
}

// skipSpace is the index of the first character at or after i that isn't a
// blank or in a comment. An unclosed comment stops it at its /*.
func (fr *frame) skipSpace(i int) int {
	for i < len(fr.cells) {
		switch {
		case isBlank(fr.cells[i].c):
			i++
		case fr.cells[i].c == '/' && fr.at(i+1) == '*':
			end, ok := fr.commentEnd(i)
			if !ok {
				return i
			}

			i = end
		default:
			return i
		}
	}

	return i
}
