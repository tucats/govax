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
					a.declItem(item, &initials)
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

// declared is one name's declaration once its factored lists are
// expanded (11.1.3): its level, its bounds, and its words, each in the
// order they apply, the name's own first and each list's around it after.
type declared struct {
	name  *ast.Name
	level int
	dims  []dimsAt
	attrs []*ast.Attr
}

// expand turns a declaration into one per name, giving each name of a
// factored list the attributes, bounds, and level written outside it:
// DECLARE (A, B CHARACTER(10)) CHARACTER(4); is A CHARACTER(4) and B
// CHARACTER(10) CHARACTER(4), which is CHARACTER twice. The parser keeps
// the lists as written, so its dump shows them; sema reads one name at a
// time. A level inside a factored list and another outside it are
// structures' (subtask 7), so the inner one simply wins here.
func expand(item *ast.DeclItem, outer declared) []declared {
	here := declared{level: item.Level, attrs: slices.Concat(item.Attrs, outer.attrs)}
	if here.level == 0 {
		here.level = outer.level
	}

	if item.Dims != nil {
		pos := item.Pos
		if item.Name != nil {
			pos = item.Name.Pos
		}

		here.dims = append(here.dims, dimsAt{pos, item.Dims})
	}

	here.dims = append(here.dims, outer.dims...)

	if item.Name != nil {
		here.name = item.Name

		return []declared{here}
	}

	var out []declared
	for _, inner := range item.Factored {
		out = append(out, expand(inner, here)...)
	}

	return out
}

// declItem reads one declaration, a name or a factored list of them, into
// an attribute set per name.
func (a *analyzer) declItem(item *ast.DeclItem, initials *[]pendingInitial) {
	for _, d := range expand(item, declared{}) {
		a.declName(d, initials)
	}
}

// declName declares one name with its attribute set.
func (a *analyzer) declName(d declared, initials *[]pendingInitial) {
	name := d.name
	set := a.mergeAttributes(name.Name, name.Pos, d.level, d.dims, d.attrs)

	if d.level != 0 {
		a.notImpl(name.Pos, "a structure")

		return
	}

	sym := &Symbol{Name: name.Name, Class: Variable, Pos: name.Pos, Attributes: set}

	if old := a.block.names[name.Name]; old != nil {
		a.report("DUPDECL", name.Pos, name.Name, old.Pos.Line.Number)

		return
	}

	a.declare(sym)

	if set.Dims != nil && !set.Broken {
		a.notImpl(name.Pos, "an array")

		sym.broken = true
	}

	a.attributes(sym, set)

	if initial := set.word(fieldInitial); initial != nil && !sym.broken {
		*initials = append(*initials, pendingInitial{sym, initial})
	}
}

// subsetWords are the attributes the subset compiles (Phase 120's A.2).
var subsetWords = map[string]bool{
	"FIXED": true, "BINARY": true, "CHARACTER": true, "AUTOMATIC": true, "INITIAL": true,
}

// attributes gives a variable the subset's type from its attribute set:
// FIXED BINARY, FIXED, or BINARY, with a precision on any; CHARACTER with
// its length; AUTOMATIC, the default; and INITIAL, read later. Any other
// word is NOTIMPL. A set reported wrong, or with a word the subset lacks,
// leaves the variable broken.
func (a *analyzer) attributes(sym *Symbol, set *Attributes) {
	if set.Broken {
		sym.broken = true
	} else {
		for _, attr := range set.given {
			if name := canonical(attr.Name); !subsetWords[name] {
				a.notImpl(attr.Pos, "the "+name+" attribute")

				sym.broken = true
			}
		}
	}

	switch {
	case sym.broken:
		sym.Type = invalid
	case set.Data == CharacterData:
		sym.Type = Char(a.length(sym, set.word(fieldData), set.Extent))
	case len(set.given) == 0:
		a.report("DEFAULTED", sym.Pos, sym.Name)

		sym.Defaulted = true
		sym.Type = Binary(MaxBinary)
	default:
		sym.Type = Binary(a.precision(sym, set.word(fieldPrecision), set.Precision))
	}
}

// length is a CHARACTER attribute's length: 1 if none is given, else an
// integer constant from 0 to 32767 (8.3). A length that is an expression is
// an AUTOMATIC variable's extent, and * a parameter's: both later phases'.
func (a *analyzer) length(sym *Symbol, attr *ast.Attr, extent ast.Expr) int {
	if extent == nil {
		return 1
	}

	{
		switch arg := extent.(type) {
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
func (a *analyzer) precision(sym *Symbol, attr *ast.Attr, args []ast.Expr) int {
	if attr == nil {
		return MaxBinary
	}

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
