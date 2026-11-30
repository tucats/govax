package sema

import (
	"math/big"
	"slices"
	"strings"

	"github.com/tucats/govax/internal/pli/ast"
)

// pendingInitial is a variable's INITIAL attribute, read once every
// declaration has been, so that a name in it is known to be a variable
// (and so not a constant) rather than taken for an undeclared one.
type pendingInitial struct {
	sym  *Symbol
	attr *ast.Attr
}

// declarations reads every DECLARE statement of the block, wherever it
// stands among the statements (11.2), and every statement's label, in the
// order they come, then the INITIAL values.
func (a *analyzer) declarations(stmts []ast.Stmt) {
	var initials []pendingInitial

	var walk func([]ast.Stmt)

	walk = func(stmts []ast.Stmt) {
		for _, s := range stmts {
			a.label(s)

			switch s := s.(type) {
			case *ast.Declare:
				for _, item := range s.Items {
					a.declItem(item, nil, &initials)
				}
			case *ast.Do:
				walk(s.Body)
			case *ast.Bad:
				walk(s.Body)
			}
		}
	}

	walk(stmts)

	for _, p := range initials {
		a.initial(p.sym, p.attr)
	}
}

// declItem reads one declaration. A factored list's attributes (11.1.3)
// apply to each declaration inside it, after that declaration's own: so in
// DECLARE (A, B CHARACTER(10)) CHARACTER(4); B has CHARACTER twice.
func (a *analyzer) declItem(item *ast.DeclItem, outer []*ast.Attr, initials *[]pendingInitial) {
	if item.Level != 0 {
		a.notImpl(item.Pos, "a structure")

		return
	}

	attrs := slices.Concat(item.Attrs, outer)

	if item.Name == nil {
		for _, inner := range item.Factored {
			a.declItem(inner, attrs, initials)
		}

		return
	}

	name := item.Name
	sym := &Symbol{Name: name.Name, Class: Variable, Pos: name.Pos}

	if old := a.block.names[name.Name]; old != nil {
		a.report("DUPDECL", name.Pos, name.Name, old.Pos.Line.Number)

		return
	}

	a.declare(sym)

	if item.Dims != nil {
		a.notImpl(name.Pos, "an array")

		sym.broken = true
	}

	initial := a.attributes(sym, attrs)
	if initial != nil && !sym.broken {
		*initials = append(*initials, pendingInitial{sym, initial})
	}
}

// typeWords are the attributes that make up the subset's types, each with
// the one name messages use for it.
var typeWords = map[string]string{
	"FIXED": "FIXED", "BINARY": "BINARY", "BIN": "BINARY",
	"CHARACTER": "CHARACTER", "CHAR": "CHARACTER",
	"AUTOMATIC": "AUTOMATIC", "AUTO": "AUTOMATIC",
	"INITIAL": "INITIAL", "INIT": "INITIAL",
}

// attributes completes a variable's attributes (A.2): FIXED and BINARY in
// either order or alone, with a precision on either; CHARACTER with its
// length; AUTOMATIC, the default; and INITIAL, returned to be read later.
// Anything else is NOTIMPL, and a contradiction or a repetition an error;
// either leaves the variable broken.
func (a *analyzer) attributes(sym *Symbol, attrs []*ast.Attr) *ast.Attr {
	seen := map[string]*ast.Attr{}

	var precision *ast.Attr

	for _, attr := range attrs {
		word, known := typeWords[attr.Name]
		if !known {
			a.notImpl(attr.Pos, "the "+attr.Name+" attribute")

			sym.broken = true

			continue
		}

		if seen[word] != nil {
			a.report("DUPATTR", attr.Pos, sym.Name, word)

			sym.broken = true

			continue
		}

		seen[word] = attr

		if (word == "FIXED" || word == "BINARY") && attr.Parens {
			if precision != nil {
				a.report("DUPATTR", attr.Pos, sym.Name, "a precision")

				sym.broken = true
			}

			precision = attr
		}
	}

	if seen["CHARACTER"] != nil {
		for _, arithmetic := range []string{"FIXED", "BINARY"} {
			if other := seen[arithmetic]; other != nil {
				a.report("CONFLICT", other.Pos, sym.Name, "CHARACTER", arithmetic)

				sym.broken = true
			}
		}
	}

	switch {
	case sym.broken:
		sym.Type = invalid
	case seen["CHARACTER"] != nil:
		sym.Type = Char(a.length(sym, seen["CHARACTER"]))
	case len(attrs) == 0:
		a.report("DEFAULTED", sym.Pos, sym.Name)

		sym.Defaulted = true
		sym.Type = Binary(MaxBinary)
	default:
		sym.Type = Binary(a.precision(sym, precision))
	}

	return seen["INITIAL"]
}

// length is a CHARACTER attribute's length: 1 if none is given, else an
// integer constant from 0 to 32767 (8.3). A length that is an expression is
// an AUTOMATIC variable's extent, and * a parameter's: both later phases'.
func (a *analyzer) length(sym *Symbol, attr *ast.Attr) int {
	if !attr.Parens {
		return 1
	}

	if len(attr.Args) == 1 {
		switch arg := attr.Args[0].(type) {
		case *ast.Star:
			a.notImpl(arg.Pos, "CHARACTER(*)")

			sym.broken = true

			return 0
		case *ast.Number:
			if n, ok := smallInteger(arg.Token.Value, arg.Token.Scale); ok && n <= MaxLength {
				return n
			}
		case *ast.BadExpr:
			sym.broken = true

			return 0
		default:
			a.notImpl(arg.Position(), "a CHARACTER length that isn't an integer constant")

			sym.broken = true

			return 0
		}
	}

	a.report("BADLENGTH", attr.Pos, sym.Name, MaxLength)

	sym.broken = true

	return 0
}

// precision is a FIXED BINARY variable's precision: 31 if none is given
// (Table 8-1), else (p) or (p,0), p from 1 to 31. A scale factor other than
// 0 is a scaled binary number (Phase 123's).
func (a *analyzer) precision(sym *Symbol, attr *ast.Attr) int {
	if attr == nil {
		return MaxBinary
	}

	args := attr.Args
	if len(args) == 2 {
		if q, ok := args[1].(*ast.Number); ok {
			if n, ok := smallInteger(q.Token.Value, q.Token.Scale); ok && n == 0 {
				args = args[:1]
			}
		}

		if len(args) == 2 {
			a.notImpl(args[1].Position(), "a scale factor")

			sym.broken = true

			return MaxBinary
		}
	}

	if len(args) == 1 {
		if p, ok := args[0].(*ast.Number); ok {
			if n, ok := smallInteger(p.Token.Value, p.Token.Scale); ok && n >= 1 && n <= MaxBinary {
				return n
			}
		}

		if _, bad := args[0].(*ast.BadExpr); bad {
			sym.broken = true

			return MaxBinary
		}
	}

	a.report("BADPRECISION", attr.Pos, sym.Name, MaxBinary)

	sym.broken = true

	return MaxBinary
}

// smallInteger is a number token's value if it is an integer (scale 0) that
// fits in an int of a sensible size.
func smallInteger(text string, scale int) (int, bool) {
	if scale != 0 {
		return 0, false
	}

	v, ok := new(big.Int).SetString(strings.TrimSuffix(text, "."), 10)
	if !ok || !v.IsInt64() || v.Int64() > 1<<20 {
		return 0, false
	}

	return int(v.Int64()), true
}

// initial reads a variable's INITIAL attribute (11.1.5). The subset takes
// one item, a constant (a signed one, a constant expression, or a string,
// replicated or not), converted to the variable's type as an assignment
// would convert it.
func (a *analyzer) initial(sym *Symbol, attr *ast.Attr) {
	if len(attr.Initial) != 1 {
		a.report("TOOMANYINIT", attr.Pos, sym.Name, len(attr.Initial))

		return
	}

	item := attr.Initial[0]

	switch {
	case item.Factor != nil:
		a.notImpl(item.Pos, "an INITIAL iteration factor")

		return
	case item.Star:
		a.notImpl(item.Pos, "INITIAL(*)")

		return
	}

	a.constant = true
	value := a.expr(item.Value)
	a.constant = false

	if value.Type().Kind == Invalid {
		return
	}

	converted, ok := a.convertTo(value, sym.Type, item.Pos)
	if !ok {
		return
	}

	c, isConst := converted.(*Const)
	if !isConst {
		a.notImpl(item.Pos, "an INITIAL value that isn't a constant")

		return
	}

	sym.Initial = c
}

// lookup returns the symbol a name in an expression refers to. A name the
// block doesn't declare is declared now, FIXED BINARY(31) AUTOMATIC, with a
// warning (11.1.1), unless it is the procedure's own name: that is an
// entry constant in the scope around it (recursion is Phase 125's). nil
// means the name was reported.
func (a *analyzer) lookup(name *ast.Name) *Symbol {
	if sym := a.block.names[name.Name]; sym != nil {
		return sym
	}

	if name.Name == a.block.Name {
		a.notImpl(name.Pos, "a reference to the procedure "+name.Name)

		return nil
	}

	sym := &Symbol{Name: name.Name, Class: Variable, Pos: name.Pos, Type: Binary(MaxBinary), Implicit: true}
	a.declare(sym)
	a.report("IMPLICIT", name.Pos, name.Name)

	return sym
}

// layout places the block's variables in its frame, below FP: longwords
// first, then words, then bytes and character strings, each kind in the
// order declared, so that every binary variable is on its own boundary
// with no padding between them (A.2). The frame's size is a whole number
// of longwords, so SP stays longword aligned.
func (a *analyzer) layout(block *Block) {
	var vars []*Symbol

	for _, sym := range block.Symbols {
		if sym.Class == Variable && !sym.broken {
			vars = append(vars, sym)
		}
	}

	slices.SortStableFunc(vars, func(x, y *Symbol) int {
		return y.Type.Align() - x.Type.Align()
	})

	size := 0

	for _, sym := range vars {
		size += sym.Type.Size()
		sym.Offset = -size
	}

	block.FrameSize = (size + 3) &^ 3
}
