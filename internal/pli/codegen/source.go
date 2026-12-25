package codegen

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/tucats/govax/internal/dbgtable"
	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/pli/source"
)

// sourceLines writes the program's lines into the MACRO file as comments,
// each once, in the routine whose code it starts (PHASE-132's Decision 1).
// The code generator asks for a statement's lines as it reaches the
// statement's code (statement), and for whatever is left at the end (rest).
//
// A PL/I program's code isn't in source order: a begin block, an ON-unit,
// or an internal procedure is a routine of its own, written after the one
// it's in. So each line has an owner, the routine of the first statement
// (in source order) that ends on or after it: a block's statements and the
// comments and declarations before them go with the block, and the line a
// block starts on with its parent, whose call is there. A routine writes
// its own lines, those not yet written up to the end of the statement it
// has reached. Where a routine's code is of a line it hasn't just shown
// (another routine's line, a loop's test after its body, the first line
// of a statement over several), it writes a repeat mark, so that the
// last comment before any instruction names its line, as the traceback
// and the debugger read it (internal/dbgtable).
//
// Lines are numbered as the listing numbers them, every line read counted
// (source.Line's Listing), with an included line's depth before its number.
type sourceLines struct {
	lines []*source.Line

	// joined says the compilation is of several files joined by +, so each
	// file's first line is marked with the file's name.
	joined bool

	// order is each line's place in lines; first is the index in its
	// file's Text of each line's first character, for the lines that have
	// any.
	order map[*source.Line]int
	first map[*source.Line]int

	// owner is each line's routine, by its place in lines (nil for a line
	// after every statement, which rest writes); written says which lines
	// have been written; shown is the line each routine's last comment
	// (a line's or a repeat mark) gave, as its number in the listing.
	owner   []*ir.Routine
	written []bool
	shown   map[*ir.Routine]int

	// current is the file of the last line written, and files counts the
	// files the command named, for the comments marking where a file
	// starts or reading goes back to one.
	current *source.File
	files   int
}

// newSourceLines makes the tracker of the lines read, with each line's
// owner among prog's routines (taken in the order they are written).
func newSourceLines(lines []*source.Line, joined bool, prog *ir.Program) *sourceLines {
	s := &sourceLines{
		lines:   lines,
		joined:  joined,
		order:   make(map[*source.Line]int, len(lines)),
		first:   map[*source.Line]int{},
		owner:   make([]*ir.Routine, len(lines)),
		written: make([]bool, len(lines)),
		shown:   map[*ir.Routine]int{},
	}

	texts := map[*source.Text]bool{}

	for i, line := range lines {
		s.order[line] = i

		if text := line.File.Text; text != nil && !texts[text] {
			texts[text] = true

			for j, p := range text.Pos {
				if _, ok := s.first[p.Line]; !ok && p.Line != nil {
					s.first[p.Line] = j
				}
			}
		}
	}

	if prog != nil {
		s.own(prog)
	}

	return s
}

// own gives each line its owner: the routine of the first statement, in
// source order, that ends on or after it. Statements that start at one
// place are ordered by their routines' order in the file, so a block's
// first line is its parent's.
func (s *sourceLines) own(prog *ir.Program) {
	type stmt struct {
		start, column, routine, end int
		r                           *ir.Routine
	}

	var stmts []stmt

	for ri, r := range prog.Routines {
		for _, b := range r.Blocks {
			for _, st := range b.Stmts {
				// (A line expanded in line here is still its own
				// routine's to show.)
				line, ok := st.(*ir.Line)
				if !ok || line.Pos.Line == nil || line.Inlined {
					continue
				}

				start, known := s.order[line.Pos.Line]
				if !known {
					continue
				}

				stmts = append(stmts, stmt{start, line.Pos.Column, ri, s.order[s.endOf(line.Pos)], r})
			}
		}
	}

	slices.SortStableFunc(stmts, func(a, b stmt) int {
		return cmp.Or(cmp.Compare(a.start, b.start), cmp.Compare(a.column, b.column), cmp.Compare(a.routine, b.routine))
	})

	// A sweep: for each line, the first statement still ending at or after
	// it.
	next := 0

	for i := range s.lines {
		for next < len(stmts) && stmts[next].end < i {
			next++
		}

		if next < len(stmts) {
			s.owner[i] = stmts[next].r
		}
	}
}

// statement is the comment lines for the statement of routine r that
// starts at pos: r's lines not yet written up to the one the statement's
// semicolon is on, so a statement continued over several lines is shown
// whole before its code, and comments and declarations before it come
// with it; then, unless the last of them is the line the statement starts
// on, a repeat mark for that line.
func (s *sourceLines) statement(r *ir.Routine, pos source.Pos) []string {
	if pos.Line == nil {
		return nil
	}

	var w macgen.Writer

	last := s.order[s.endOf(pos)]

	for i := 0; i <= last; i++ {
		if !s.written[i] && s.owner[i] == r {
			s.write(&w, i)
			s.shown[r] = s.lines[i].Listing
		}
	}

	if start := pos.Line.Listing; start > 0 && s.shown[r] != start {
		w.AddLines(dbgtable.RepeatLine(start))
		s.shown[r] = start
	}

	return w.Lines()
}

// mark is the comment for a statement whose code is here but whose lines
// are shown elsewhere: one of another routine's, expanded in line in
// routine r. Only the repeat mark that names its line, so that the last
// comment before its instructions is its own.
func (s *sourceLines) mark(r *ir.Routine, pos source.Pos) []string {
	if pos.Line == nil || pos.Line.Listing <= 0 || s.shown[r] == pos.Line.Listing {
		return nil
	}

	s.shown[r] = pos.Line.Listing

	return []string{dbgtable.RepeatLine(pos.Line.Listing)}
}

// rest is the comment lines for every line not yet written: those after
// the last procedure's END, and any whose routine never reached them.
func (s *sourceLines) rest() []string {
	var w macgen.Writer

	for i := range s.lines {
		if !s.written[i] {
			s.write(&w, i)
		}
	}

	return w.Lines()
}

// endOf is the line the statement starting at pos ends on: the line of the
// first semicolon after pos in its file that isn't in a string constant or
// ends a % statement (an %INCLUDE in the middle of the statement, say).
// (Comments are already blanks in the text.) A statement with no semicolon
// after it, which the parser would have reported, ends on its own line.
func (s *sourceLines) endOf(pos source.Pos) *source.Line {
	i, ok := s.first[pos.Line]
	if !ok {
		return pos.Line
	}

	text := pos.Line.File.Text
	chars := text.Chars

	for i < len(chars) && text.Pos[i].Line == pos.Line && text.Pos[i].Column < pos.Column {
		i++
	}

	quoted, percent := false, false

	for ; i < len(chars); i++ {
		switch c := chars[i]; {
		case c == '\'':
			// A doubled apostrophe in a string turns quoting off and on
			// again, which leaves it on: the right answer.
			quoted = !quoted
		case c == '%' && !quoted:
			percent = true
		case c == ';' && !quoted && percent:
			percent = false
		case c == ';' && !quoted:
			return text.Pos[i].Line
		}
	}

	return pos.Line
}

// write writes lines[i] as a comment, after a comment where a file starts
// or reading goes back to one.
func (s *sourceLines) write(w *macgen.Writer, i int) {
	line := s.lines[i]
	s.written[i] = true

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

	w.SourceLineAt(line.Depth(), line.Listing, line.Text)
}
