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

// declarations reads the declarations of the block being read, wherever
// they stand among its statements (11.2): every DECLARE statement, every
// statement's label, and the names of the blocks nested in it, in the order
// they come; then the nested blocks' own. INITIAL values and BASED pointers
// are read once every block's declarations have been.
func (a *analyzer) declarations(stmts []ast.Stmt) {
	var inner []*ast.Block

	walkStatements(stmts, func(s ast.Stmt) {
		a.label(s)

		switch s := s.(type) {
		case *ast.Declare:
			a.declareStmt(s)
		case *ast.BlockStmt:
			a.blockName(s)
			inner = append(inner, s.Block)
		}
	})

	for _, b := range inner {
		a.buildBlock(b, a.block)
	}
}

// declareStmt reads a DECLARE statement's items into the block being read.
func (a *analyzer) declareStmt(s *ast.Declare) {
	for _, item := range s.Items {
		a.declItem(item)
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
func (a *analyzer) declItem(item *ast.DeclItem) {
	for _, d := range expand(item, declared{}) {
		a.declName(d)
	}
}

// declName declares one name with its attribute set. Its class is its
// data type's: ENTRY or FILE without VARIABLE is a constant (13.2.1.1,
// 16.1.1), BUILTIN the built-in, anything else a variable.
func (a *analyzer) declName(d declared) {
	name := d.name
	set := a.mergeAttributes(name.Name, name.Pos, d.level, d.dims, d.attrs)

	if d.level != 0 {
		a.notImpl(name.Pos, "a structure")

		return
	}

	sym := &Symbol{Name: name.Name, Class: declaredClass(set), Pos: name.Pos, Attributes: set}
	sym.External = isExternal(set)

	if old := a.block.names[name.Name]; old != nil {
		a.clash(old, sym)

		return
	}

	a.declare(sym)
	a.external(sym)

	if set.Locator != nil {
		a.based = append(a.based, pendingBased{a.block, set.Locator})
	}

	if sym.Class == Builtin {
		a.builtinDeclared(sym, set)

		return
	}

	if set.Dims != nil && !set.Broken {
		a.notImpl(name.Pos, "an array")

		sym.broken = true
	}

	a.attributes(sym, set)

	if sym.Class == Variable && a.block.Kind == FileBlock && !sym.broken {
		a.outsideVariable(sym, set)
	}

	if initial := set.word(fieldInitial); initial != nil && !sym.broken {
		a.initials = append(a.initials, pendingInitial{sym, initial})
	}
}

// declaredClass is the class a declaration's attribute set gives its name.
func declaredClass(set *Attributes) Class {
	switch {
	case set.Builtin:
		return Builtin
	case set.Data == EntryData && !set.Variable:
		return Entry
	case set.Data == FileData && !set.Variable:
		return File
	}

	return Variable
}

// isExternal reports whether a declaration makes its name EXTERNAL: written
// so, or a file or entry constant, which are EXTERNAL unless INTERNAL is
// written (16.1.1, 13.2.1.1). The rest of the scope rules are completion's
// (A.5).
func isExternal(set *Attributes) bool {
	switch set.Scope {
	case ExternalScope:
		return true
	case InternalScope:
		return false
	}

	return declaredClass(set) == Entry || declaredClass(set) == File
}

// builtinDeclared checks a name declared BUILTIN: a built-in of VAX-11
// PL/I, with no other attribute (Table 7-3: BUILTIN "may not be specified
// with any other attributes").
func (a *analyzer) builtinDeclared(sym *Symbol, set *Attributes) {
	if builtins[sym.Name] == notBuiltin {
		a.report("NOTBUILTIN", sym.Pos, sym.Name)

		sym.broken = true
	}

	for _, attr := range set.given {
		if name := canonical(attr.Name); name != "BUILTIN" && !set.Broken {
			a.report("ATTRCONFLICT", attr.Pos, sym.Name, "BUILTIN", name)

			sym.broken = true

			return
		}
	}
}

// outsideVariable judges a variable declared outside every procedure
// (11.1.4): it may have any storage class but AUTOMATIC, and is STATIC if
// it has none, so its storage is subtask 9's.
func (a *analyzer) outsideVariable(sym *Symbol, set *Attributes) {
	if set.Storage == AutomaticStorage {
		a.report("OUTSIDEAUTO", set.word(fieldStorage).Pos, sym.Name)
	} else {
		a.notImpl(sym.Pos, "a STATIC variable declared outside every procedure")
	}

	sym.broken = true
	sym.Type = invalid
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

// layout places the block's variables in its frame, below FP: longwords
// first, then words, then bytes and character strings, each kind in the
// order declared, so that every binary variable is on its own boundary
// with no padding between them (A.2). The frame's size is a whole number
// of longwords, so SP stays longword aligned.
func (a *analyzer) layout(block *Block) {
	var vars []*Symbol

	for _, sym := range block.Symbols {
		if sym.Class == Variable && !sym.broken && !sym.Parameter {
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
