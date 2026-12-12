package edt

import (
	"strconv"

	"github.com/tucats/govax/internal/edt/buffer"
)

// This file is line mode's commands for files and numbers (the manual's
// Part III, and testdata/edt167b's W01, W02, and W03, edt167c's X01, X04,
// and X05): WRITE, INCLUDE, PRINT, and RESEQUENCE. The files are the
// FileSystem's; files.go has EXIT and the summary WRITE shares.

// errResequence is RESEQUENCE's when the numbers it would give don't fit
// between the lines around the range (W02), with or without /SEQUENCE.
const errResequence = "Range specified by /SEQUENCE would cause duplicate or non-sequential numbers"

// printPage is how many lines PRINT puts on a page, each page beginning
// with a form feed and two empty lines (the manual's PRINT; W03).
const printPage = 60

// rangeOrWhole reads [=buffer] [range] for a command whose range is the
// whole buffer when none is given (WRITE, PRINT, RESEQUENCE), and the
// buffer named, nil for none.
func (s *session) rangeOrWhole(sc *scanner) (lineList, *buffer.Buffer, *cmdError) {
	named, err := s.bufferSpec(sc)
	if err != nil {
		return lineList{}, nil, err
	}

	b := s.buffers.Current()
	if named != nil {
		b = named
	}

	r, given, err := s.rangeSpec(sc, b)
	if err != nil {
		return lineList{}, nil, err
	}

	if !given {
		r = lineList{buf: b, lines: spanOf(0, b.Len())}
	}

	return r, named, nil
}

// requiredSpec reads a command's file, "File specification required"
// when there is none (WRITE, INCLUDE, PRINT).
func requiredSpec(sc *scanner) (string, *cmdError) {
	spec := fileSpec(sc)
	if spec == "" {
		return "", &cmdError{msg: msgSpecRequired, bare: true}
	}

	return spec, nil
}

// linesOf is the lines at indices of b.
func linesOf(b *buffer.Buffer, indices []int) []buffer.Line {
	lines := make([]buffer.Line, 0, len(indices))

	for _, i := range indices {
		if l, ok := b.Line(i); ok {
			lines = append(lines, l)
		}
	}

	return lines
}

// writeCommand is WRITE file [=buffer] [range] [/SEQUENCE[:i[:n]]]: the
// range (the whole buffer if none) written to a new file, EDT's own
// attributes, and the summary as EXIT's ("... 3 lines", "... No lines").
// EDT stays in its buffer, at its line (W01).
func (s *session) writeCommand(sc *scanner) (bool, *cmdError) {
	lead, err := qualifiers(sc, "SEQUENCE")
	if err != nil {
		return false, err
	}

	spec, err := requiredSpec(sc)
	if err != nil {
		return false, err
	}

	r, _, err := s.rangeOrWhole(sc)
	if err != nil {
		return false, err
	}

	quals, err := qualifiers(sc, "SEQUENCE")
	if err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	b := s.buffers.Keep(r.buf)
	s.writeFile(spec, linesOf(b, r.existing()), sequenceOf(append(lead, quals...)), nil)

	return false, nil
}

// includeCommand is INCLUDE file [=buffer] [range]: the file's lines put
// above the range's first line (the buffer's current line with none),
// numbered there as INSERT's, the file's own sequence numbers dropped;
// the current line stays. A buffer named becomes current. It says nothing
// unless the file can't be read: "Include file does not exist" or "could
// not be opened", "File name:" and the file, and RMS's reasons, no buffer
// made (W01, X05).
func (s *session) includeCommand(sc *scanner) (bool, *cmdError) {
	if _, err := qualifiers(sc); err != nil {
		return false, err
	}

	spec, err := requiredSpec(sc)
	if err != nil {
		return false, err
	}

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
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	at := b.Current()
	if given {
		b, at = r.buf, r.first
	}

	def := ""
	if s.input != nil {
		def = s.input.Name
	}

	texts, ferr := s.files.Include(spec, def)
	if ferr != nil {
		s.includeError(ferr)

		return false, nil
	}

	if named != nil {
		b = s.selectBuffer(b)
	} else {
		b = s.buffers.Keep(b)
	}

	b.Insert(at, texts)

	return false, nil
}

// includeError shows why INCLUDE's file couldn't be read.
func (s *session) includeError(err error) {
	ie, ok := err.(*IncludeError)
	if !ok {
		s.write(msgIncludeFailed + "\n" + err.Error() + "\n")

		return
	}

	msg := msgIncludeFailed
	if ie.Missing {
		msg = msgNoInclude
	}

	s.write(msg + "\n" + msgFileName + ie.Name + "\n" + ie.Text + "\n")
}

// printCommand is PRINT file [=buffer] [range]: the range (the whole
// buffer if none) written to a new file as line mode shows it, each line
// its number in twelve columns and its text, a form feed record and two
// empty ones before every 60 lines (W03). It says nothing; EDT stays in
// its buffer.
func (s *session) printCommand(sc *scanner) (bool, *cmdError) {
	if _, err := qualifiers(sc); err != nil {
		return false, err
	}

	spec, err := requiredSpec(sc)
	if err != nil {
		return false, err
	}

	r, _, err := s.rangeOrWhole(sc)
	if err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	b := s.buffers.Keep(r.buf)

	req := WriteRequest{Spec: spec}
	if s.input != nil {
		req.Default = s.input.Name
	}

	for n, l := range linesOf(b, r.existing()) {
		if n%printPage == 0 {
			req.Lines = append(req.Lines, "\f", "", "")
		}

		req.Lines = append(req.Lines, s.printedLine(l))
	}

	if _, err := s.files.Write(req); err != nil {
		s.fileError(err)
	}

	return false, nil
}

// printedLine is a line as PRINT writes it: as TYPE shows it, with its
// number, its tabs taken to the stops, and its symbols, but not broken
// at the screen's width (unconfirmed: the probe's lines had no tabs or
// symbols, and whether SET NONUMBERS or SET CASE change PRINT's lines
// wasn't tried; they don't here).
func (s *session) printedLine(l buffer.Line) string {
	num := l.Num.Column()

	return num + s.symbols(l.Text, len(num))
}

// resequenceCommand is RESEQUENCE [=buffer] [range] [/SEQUENCE[:i[:n]]]:
// the range's lines (the whole buffer if none; a list taken first to
// last) numbered from i by n, 1 by 1 unless given, fractions, repeats,
// and numbers past 65535 taken (W02, X04). Numbers that wouldn't stay
// above the line before the range and below the line after are refused,
// nothing changed. The buffer becomes current; the current line stays.
func (s *session) resequenceCommand(sc *scanner) (bool, *cmdError) {
	r, _, err := s.rangeOrWhole(sc)
	if err != nil {
		return false, err
	}

	quals, err := qualifiers(sc, "SEQUENCE")
	if err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	initial, step := buffer.One, buffer.One

	for _, q := range quals {
		if len(q.texts) > 0 {
			initial, _ = buffer.ParseNumber(q.texts[0])
		}

		if len(q.texts) > 1 {
			step, _ = buffer.ParseNumber(q.texts[1])
		}
	}

	b := s.selectBuffer(r.buf)

	from, to, ok := r.span()
	if !ok {
		s.write("No lines resequenced\n")

		return false, nil
	}

	last := initial + buffer.Number(to-from)*step

	if l, ok := b.Line(from - 1); ok && from > 0 && initial <= l.Num {
		s.write(errResequence + "\n")

		return false, nil
	}

	if l, ok := b.Line(to + 1); ok && last >= l.Num {
		s.write(errResequence + "\n")

		return false, nil
	}

	for i := from; i <= to; i++ {
		b.SetNumber(i, initial+buffer.Number(i-from)*step)
	}

	n := to - from + 1

	word := "lines"
	if n == 1 {
		word = "line"
	}

	s.write(strconv.Itoa(n) + " " + word + " resequenced\n")

	return false, nil
}
