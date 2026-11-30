package codegen

import (
	"strconv"

	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/source"
)

// sourceLines writes the program's lines into the MACRO file as comments,
// each once, in the order the source pass read them. The code generator
// asks for a statement's lines as it reaches the statement's code
// (statement), and for whatever is left at the end (rest); a line already
// written is never written again, so the IR's two Line marks on one line
// (an IF and the action on its line) write it once.
type sourceLines struct {
	text *source.Text

	// joined says the compilation is of several files joined by +, so each
	// file's first line is marked with the file's name.
	joined bool

	// order is each line's place in text.Lines; first is the index in
	// text.Chars of each line's first character, for the lines that have
	// any.
	order map[*source.Line]int
	first map[*source.Line]int

	// next is the place in text.Lines of the first line not yet written.
	next int

	// current is the file of the last line written, and files counts the
	// files the command named, for the comments marking where a file
	// starts or reading goes back to one.
	current *source.File
	files   int
}

// newSourceLines makes the tracker of text's lines.
func newSourceLines(text *source.Text, joined bool) *sourceLines {
	s := &sourceLines{
		text:   text,
		joined: joined,
		order:  make(map[*source.Line]int, len(text.Lines)),
		first:  map[*source.Line]int{},
	}

	for i, line := range text.Lines {
		s.order[line] = i
	}

	for i, p := range text.Pos {
		if _, ok := s.first[p.Line]; !ok && p.Line != nil {
			s.first[p.Line] = i
		}
	}

	return s
}

// statement is the comment lines for the statement that starts at pos:
// every line not yet written up to the one the statement's semicolon is
// on, so a statement continued over several lines is shown whole before
// its code, and comments and declarations before it come with it.
func (s *sourceLines) statement(pos source.Pos) []string {
	if pos.Line == nil {
		return nil
	}

	return s.through(s.order[s.endOf(pos)])
}

// rest is the comment lines for every line not yet written: those after
// the last procedure's END.
func (s *sourceLines) rest() []string {
	return s.through(len(s.text.Lines) - 1)
}

// endOf is the line the statement starting at pos ends on: the line of the
// first semicolon after pos that isn't in a string constant. (Comments are
// already blanks in the text.) A statement with no semicolon after it,
// which the parser would have reported, ends on its own line.
func (s *sourceLines) endOf(pos source.Pos) *source.Line {
	i, ok := s.first[pos.Line]
	if !ok {
		return pos.Line
	}

	chars := s.text.Chars

	for i < len(chars) && s.text.Pos[i].Line == pos.Line && s.text.Pos[i].Column < pos.Column {
		i++
	}

	quoted := false

	for ; i < len(chars); i++ {
		switch c := chars[i]; {
		case c == '\'':
			// A doubled apostrophe in a string turns quoting off and on
			// again, which leaves it on: the right answer.
			quoted = !quoted
		case c == ';' && !quoted:
			return s.text.Pos[i].Line
		}
	}

	return pos.Line
}

// through is the comment lines for the lines not yet written up to and
// including text.Lines[last], with a comment where a file starts or
// reading goes back to one.
func (s *sourceLines) through(last int) []string {
	var w macgen.Writer

	for ; s.next <= last; s.next++ {
		line := s.text.Lines[s.next]

		if line.File != s.current {
			s.current = line.File

			switch {
			case line.Number == 1 && line.Depth() > 0:
				w.Comment("%INCLUDE file " + strconv.Itoa(line.Depth()) + " deep: " + s.current.Spec)
			case line.Number == 1:
				s.files++

				if s.joined {
					w.Comment("File " + strconv.Itoa(s.files) + ": " + s.current.Spec)
				}
			default:
				w.Comment("Continuing " + s.current.Spec)
			}
		}

		w.SourceLineAt(line.Depth(), line.Number, line.Text)
	}

	return w.Lines()
}
