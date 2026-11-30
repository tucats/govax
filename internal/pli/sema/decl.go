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
// structures' (declareStmt), and the inner one wins.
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

// declName declares one name with its attribute set as written. Its class
// is its data type's: ENTRY or FILE without VARIABLE is a constant
// (13.2.1.1, 16.1.1), BUILTIN the built-in, anything else a variable. The
// set is completed later (settle), once the block's parameters are known.
// It returns the symbol, nil if the name was declared already.
func (a *analyzer) declName(d declared) *Symbol {
	name := d.name
	set := a.mergeAttributes(name.Name, name.Pos, d.level, d.dims, d.attrs)

	sym := &Symbol{Name: name.Name, Class: declaredClass(set), Pos: name.Pos, Attributes: set, Declared: set}
	sym.External = isExternal(set)

	if old := a.block.names[name.Name]; old != nil {
		a.clash(old, sym)

		return nil
	}

	a.declare(sym)

	if set.Locator != nil {
		a.based = append(a.based, pendingBased{a.block, set.Locator})
	}

	if sym.Class == Builtin {
		a.builtinDeclared(sym, set)
	}

	return sym
}

// settleBlock completes the attribute set of every name a DECLARE gave the
// block, once its parameters are marked (complete.go), and gives each
// variable what the subset compiles of it.
func (a *analyzer) settleBlock(block *Block) {
	for _, sym := range block.Symbols {
		switch {
		case sym.Declared == nil || sym.Class == Builtin:
		case sym.Member != nil:
			a.settleStructure(sym)
		default:
			a.settle(sym)
		}
	}
}

// settle completes one declared name's set, enters an EXTERNAL name in
// the compilation's table, and, for a variable, gives it the subset's type
// and reads its INITIAL later. A parameter's code is Phase 125's.
func (a *analyzer) settle(sym *Symbol) {
	// LIKE and UNION are a structure's (10.2.2.1, 10.2.2.3), and need a
	// level number.
	if d := sym.Declared; (d.Like != nil || d.Union) && !sym.Parameter {
		word, ident := d.word(fieldLike), "LIKELEVEL"
		if d.Like == nil {
			word, ident = d.word(fieldUnion), "UNIONSCALAR"
		}

		a.report(ident, word.Pos, sym.Name)

		sym.broken = true
		sym.Type = invalid

		return
	}

	where, who := inBlock, sym.Name

	switch {
	case sym.Parameter:
		where, who = asParameter, "the parameter "+sym.Name
	case sym.Block.Kind == FileBlock:
		where = outsideProcedures
	}

	set := a.complete(who, sym.Declared, where)
	sym.Attributes = set

	if set.Completed {
		sym.External = set.Scope == ExternalScope
	}

	a.external(sym)

	if set.Defaulted {
		a.report("DEFAULTED", sym.Pos, sym.Name)

		sym.Defaulted = true
	}

	if sym.Parameter {
		return
	}

	// An array whose bounds the program computes is Phase 125's: its
	// frame is sized at entry. A BASED, CONTROLLED, or DEFINED one is
	// NOTIMPL for its storage class, by attributes.
	if set.RunTimeBounds && !set.Broken {
		a.boundsLocal(sym)

		if !set.Broken && set.Storage == AutomaticStorage {
			a.notImpl(sym.Pos, "an array with bounds that aren't constants")
		}

		sym.broken = true
	}

	a.attributes(sym, set)

	if set.Bounds != nil && !sym.broken {
		a.layoutArray(sym, set)
	}

	if sym.Class == Variable && sym.Block.Kind == FileBlock && !sym.broken {
		a.outsideVariable(sym, set)
	}

	if initial := set.word(fieldInitial); initial != nil && !sym.broken {
		if sym.Array != nil {
			a.notImpl(initial.Pos, "INITIAL of an array")
		} else {
			a.initials = append(a.initials, pendingInitial{sym, initial})
		}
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

// attributes gives a variable the subset's type from its completed set:
// FIXED BINARY(p,0), or CHARACTER(n) with a constant length; AUTOMATIC;
// and INITIAL, read later. Any other word written is NOTIMPL, naming it, as
// are a scale factor and a length the program computes. A set reported
// wrong, or with a word the subset lacks, leaves the variable broken.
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
	case set.Data == CharacterData && set.RunTimeExtent:
		a.notImpl(set.Extent.Position(), "a CHARACTER length that isn't a constant")

		sym.broken = true
	case set.Data == CharacterData:
		sym.Type = Char(set.Length)
	case set.Factor != 0:
		a.notImpl(set.Precision[1].Position(), "a scale factor")

		sym.broken = true
	default:
		sym.Type = Binary(set.Digits)
	}

	if sym.broken {
		sym.Type = invalid
	}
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
// and structures first, then words, then bytes and character strings, each
// kind in the order declared (an array by its elements' kind), so that
// every binary variable and every structure is on its own boundary (A.2,
// A.8), with no padding but after a structure. The
// frame's size is a whole number of longwords, so SP stays longword
// aligned.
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

	// An array is aligned as its elements are, and takes them all; a
	// structure, whose size needn't be a multiple of its alignment, may
	// leave a gap below it.
	for _, sym := range vars {
		align := sym.Type.Align()
		size = (size + sym.Size() + align - 1) / align * align
		sym.Offset = -size
	}

	block.FrameSize = (size + 3) &^ 3
}
