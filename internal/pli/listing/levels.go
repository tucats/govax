package listing

import (
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
)

// Levels is each line's nesting level, the listing's second column, for
// the lines where a statement starts: 1 in an external procedure, and one
// more inside each internal procedure, begin block (an ON-unit's too), and
// DO group. A block's or group's opening statement and its END are at the
// level of what they hold, so an external procedure's PROCEDURE statement
// is at 1, as the manual says the outermost procedure is (the 1983
// manual's Figure A-1 is missing from the scan; where the opening
// statement goes is govax's choice). A line where several statements
// start has its first one's level. Lines with no statement starting on
// them (comments, a statement's continuation) have none.
func Levels(file *ast.File) map[*source.Line]int {
	w := levelWalker{levels: map[*source.Line]int{}}

	if file == nil {
		return w.levels
	}

	for _, proc := range file.Procedures {
		w.block(proc, 1)
	}

	return w.levels
}

// levelWalker records levels as it walks the tree.
type levelWalker struct {
	levels map[*source.Line]int
}

// at records a statement starting at pos with the level given, unless a
// statement before it on its line has one.
func (w *levelWalker) at(pos source.Pos, level int) {
	if pos.Line == nil {
		return
	}

	if _, ok := w.levels[pos.Line]; !ok {
		w.levels[pos.Line] = level
	}
}

// end records a group's or block's END, if it has one.
func (w *levelWalker) end(e *ast.End, level int) {
	if e != nil {
		w.at(e.Pos, level)
	}
}

// block walks a procedure or begin block at the level of what it holds.
func (w *levelWalker) block(b *ast.Block, level int) {
	w.at(b.Pos, level)

	for _, s := range b.Body {
		w.stmt(s, level)
	}

	w.end(b.End, level)
}

// stmt walks a statement at the level of the block or group holding it.
func (w *levelWalker) stmt(s ast.Stmt, level int) {
	if s == nil {
		return
	}

	switch s := s.(type) {
	case *ast.BlockStmt:
		w.at(s.Pos, level+1)
		w.block(s.Block, level+1)
	case *ast.Do:
		w.at(s.Pos, level+1)

		for _, inner := range s.Body {
			w.stmt(inner, level+1)
		}

		w.end(s.End, level+1)
	case *ast.If:
		w.at(s.Pos, level)
		w.stmt(s.Then, level)
		w.stmt(s.Else, level)
	case *ast.Select:
		w.at(s.Pos, level)

		for _, when := range s.Whens {
			w.at(when.Pos, level)
			w.stmt(when.Action, level)
		}

		if s.Otherwise != nil {
			w.at(s.Otherwise.Pos, level)
			w.stmt(s.Otherwise.Action, level)
		}

		w.end(s.End, level)
	case *ast.On:
		w.at(s.Pos, level)
		w.stmt(s.Unit, level)
	case *ast.Bad:
		w.at(s.Pos, level)

		for _, inner := range s.Body {
			w.stmt(inner, level)
		}

		w.end(s.End, level)
	default:
		w.at(s.Base().Pos, level)
	}
}

// Statements counts the statements in a tree, for the statistics: each
// statement, each block's END and each group's, and each WHEN and
// OTHERWISE clause.
func Statements(file *ast.File) int {
	if file == nil {
		return 0
	}

	c := statementCounter{}

	for _, s := range file.Outside {
		c.stmt(s)
	}

	for _, proc := range file.Procedures {
		c.block(proc)
	}

	return c.count
}

// statementCounter is Statements' walk.
type statementCounter struct {
	count int
}

func (c *statementCounter) end(e *ast.End) {
	if e != nil {
		c.count++
	}
}

func (c *statementCounter) block(b *ast.Block) {
	c.count++

	for _, s := range b.Body {
		c.stmt(s)
	}

	c.end(b.End)
}

func (c *statementCounter) stmt(s ast.Stmt) {
	if s == nil {
		return
	}

	switch s := s.(type) {
	case *ast.BlockStmt:
		c.block(s.Block)
	case *ast.Do:
		c.count++

		for _, inner := range s.Body {
			c.stmt(inner)
		}

		c.end(s.End)
	case *ast.If:
		c.count++
		c.stmt(s.Then)
		c.stmt(s.Else)
	case *ast.Select:
		c.count++

		for _, when := range s.Whens {
			c.count++
			c.stmt(when.Action)
		}

		if s.Otherwise != nil {
			c.count++
			c.stmt(s.Otherwise.Action)
		}

		c.end(s.End)
	case *ast.On:
		c.count++
		c.stmt(s.Unit)
	case *ast.Bad:
		c.count++

		for _, inner := range s.Body {
			c.stmt(inner)
		}

		c.end(s.End)
	default:
		c.count++
	}
}

// Ident is the external procedure's OPTIONS(IDENT('...')) string, which the
// listing's heading shows, or V001 without one (the User's Guide's Figure
// A-1, as Part A of the phase's survey read it).
func Ident(file *ast.File) string {
	if file != nil && len(file.Procedures) > 0 {
		for _, o := range file.Procedures[0].Options {
			if o.Name != "IDENT" {
				continue
			}

			if s, ok := o.Arg().(*ast.String); ok {
				return s.Token.Value
			}
		}
	}

	return "V001"
}
