package codegen

import (
	"github.com/tucats/govax/internal/fortran/ast"
	"github.com/tucats/govax/internal/fortran/source"
	"github.com/tucats/govax/internal/macgen"
)

// sourceLines copies the FORTRAN source into the MACRO file as comments,
// a stretch at a time: before the code for a statement, every line not
// yet written up to the statement's last line, so that comments and
// declarations, which make no code, appear where they are in the source,
// and each statement's lines come just before its instructions.
type sourceLines struct {
	lines []*source.Line

	// next is the index in lines of the next line to write.
	next int

	// files is the stack of files being included: files[d] is the file
	// at include depth d, whose lines are being written.
	files []*source.File

	// limit, if not -1, is the last line that may be written now: while a host's
	// code is made, its CONTAINS statement's, so that its internal procedures'
	// lines and its END come with the code after them (routineGen.generate).
	limit int

	// marked is the line the last repeat mark named (dbgtable.RepeatLine),
	// if no source line has been written since; 0 otherwise. See
	// routineGen.source.
	marked int
}

// number is the listing's number of the last line of the statement stmt, the
// line a traceback gives for its code.
func (s *sourceLines) number(stmt ast.Stmt) (int, bool) {
	if stmt == nil || stmt.Base().Source == nil {
		return 0, false
	}

	last := stmt.Base().Source.Last
	if last < 0 || last >= len(s.lines) {
		return 0, false
	}

	return s.lines[last].Number, true
}

// through writes the lines up to and including the last line of the
// statement s (nothing if they are written already, or s is nil).
func (s *sourceLines) through(w *macgen.Writer, stmt ast.Stmt) {
	if stmt == nil || stmt.Base().Source == nil {
		return
	}

	s.upTo(w, stmt.Base().Source.Last)
}

// rest writes the lines not yet written: those after the last
// statement that made code, the last unit's END among them.
func (s *sourceLines) rest(w *macgen.Writer) {
	s.upTo(w, len(s.lines)-1)

	for len(s.files) > 1 {
		w.Comment("end of " + s.files[len(s.files)-1].Spec)
		s.files = s.files[:len(s.files)-1]
	}
}

// upTo writes the lines from the next one to lines[last], each
// included file's lines between a comment naming the file and one
// marking its end. A line not Listed (INCLUDE's default, /NOLIST) leaves
// only those comments. Files joined by + are named as they start.
func (s *sourceLines) upTo(w *macgen.Writer, last int) {
	if s.limit >= 0 {
		last = min(last, s.limit)
	}

	for ; s.next <= last && s.next < len(s.lines); s.next++ {
		line := s.lines[s.next]

		for len(s.files) > line.Depth+1 || (len(s.files) == line.Depth+1 && s.files[line.Depth] != line.File) {
			w.Comment("end of " + s.files[len(s.files)-1].Spec)
			s.files = s.files[:len(s.files)-1]
		}

		if len(s.files) == line.Depth {
			switch {
			case line.Depth > 0:
				w.Comment("INCLUDE file " + line.File.Spec + ":")
			case s.next > 0:
				w.Comment("source file " + line.File.Spec + ":")
			}

			s.files = append(s.files, line.File)
		}

		if line.Listed {
			w.SourceLineAt(line.Depth, line.Number, line.Text)
		}
	}
}
