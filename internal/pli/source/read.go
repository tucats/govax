package source

import (
	"github.com/tucats/govax/internal/pli/diag"
)

// Read reads one source file into a Text, reporting problems to messages.
// The preprocessor (internal/pli/prep) calls it for each file the PLI
// command named, in turn, and for each file a %INCLUDE statement names,
// when it obeys the statement: the % statements themselves, %INCLUDE
// among them, are its business, so this pass leaves their text in the
// Text like any other.
func Read(f *File, messages *diag.List) *Text {
	r := &reader{messages: messages, text: &Text{File: f}}
	f.Text = r.text

	r.readFile(f)

	return r.text
}

// reader is one reading of a file.
type reader struct {
	messages *diag.List
	text     *Text
}

// cell is one character of a file, with where it came from. A file is read
// as one sequence of cells, each line's characters followed by a newline
// cell, so that a comment or a string can be
// scanned across lines as easily as within one.
type cell struct {
	c   byte
	pos Pos
}

// frame is a file being read: its cells and its lines.
type frame struct {
	file  *File
	cells []cell
	lines []*Line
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
	r.text.Lines = fr.lines
	i := 0

	for i < len(fr.cells) {
		switch c := fr.cells[i].c; {
		case c == '/' && fr.at(i+1) == '*':
			i = r.comment(fr, i)

		case c == '\'':
			i = r.str(fr, i)

		default:
			r.emit(c, fr.cells[i].pos)
			i++
		}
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
