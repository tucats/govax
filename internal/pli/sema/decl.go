package sema

import (
	"math/big"
	"slices"
	"strings"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/picture"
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
		case *ast.On:
			a.wrapOnUnit(s)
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
	if d := sym.Declared; d.Like != nil || d.Union {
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

	// A parameter's attributes give it its type; its storage is its
	// argument's (Phase 125's A.7). An array with * bounds takes its
	// argument's bounds from a class A descriptor (starArray).
	if sym.Parameter {
		switch {
		case set.Broken:
			sym.broken = true
		case set.Bounds != nil && (set.RunTimeBounds || slices.ContainsFunc(set.Bounds, func(b Bound) bool { return b.Star })):
			a.attributes(sym, set)

			if !sym.broken {
				a.starArray(sym, set, sym.Pos)
			}
		default:
			a.attributes(sym, set)

			if set.Bounds != nil && !sym.broken {
				a.layoutArray(sym, set)
			}
		}

		if sym.broken {
			sym.Type = invalid
		}

		return
	}

	// An AUTOMATIC array whose bounds the program computes gets them, and
	// its storage, when its block starts; a BASED one at ALLOCATE and at
	// each reference (dynamicArray); a CONTROLLED one at ALLOCATE.
	dynamic := false

	// An array of CHARACTER(n), n an expression, has elements whose size
	// is known only when its block starts, so its storage and strides are
	// too, whatever its bounds: an AUTOMATIC one is laid out at entry as an
	// array whose bounds are computed (constant ones are computed as
	// themselves). Any other storage class's is NOTIMPL.
	if set.Bounds != nil && set.RunTimeExtent && set.Data == CharacterData && !set.Varying && !set.Broken &&
		sym.Member == nil && !set.RunTimeBounds {
		if set.Storage == AutomaticStorage {
			dynamic = true
		} else {
			a.notImpl(sym.Pos, "an array of strings whose length is computed, unless it is AUTOMATIC")

			sym.broken = true
		}
	}

	if set.RunTimeBounds && !set.Broken {
		a.boundsLocal(sym)

		switch {
		case set.Broken:
			sym.broken = true
		case set.Storage == AutomaticStorage || set.Storage == DefinedStorage || set.Storage == ControlledStorage ||
			set.Storage == BasedStorage && a.referFree(sym, set):
			// A DEFINED one's bounds are computed at block entry too
			// (9.7: "the extent of a defined variable is determined at
			// the time of block activation"), its storage its base's; a
			// CONTROLLED one's at each ALLOCATE, kept with the generation.
			dynamic = true
		case set.Storage == BasedStorage:
			sym.broken = true
		default:
			class := map[Storage]string{BasedStorage: "BASED", ControlledStorage: "CONTROLLED", DefinedStorage: "DEFINED"}[set.Storage]
			a.notImpl(sym.Pos, "a "+class+" array whose bounds aren't constants")

			sym.broken = true
		}
	}

	a.attributes(sym, set)

	switch {
	case set.Bounds == nil || sym.broken:
	case dynamic:
		a.dynamicArray(sym, set)
	default:
		a.layoutArray(sym, set)
	}

	if sym.Class == Variable && sym.Block.Kind == FileBlock && !sym.broken && !a.outsideVariable(sym, set) {
		sym.broken = true
		sym.Type = invalid
	}

	a.checkStorage(sym)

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
	case set.Data == ConditionData:
		return ConditionName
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
// it has none. It reports whether the variable may stand there.
func (a *analyzer) outsideVariable(sym *Symbol, set *Attributes) bool {
	if set.Storage == AutomaticStorage {
		a.report("OUTSIDEAUTO", set.word(fieldStorage).Pos, sym.Name)

		return false
	}

	return true
}

// subsetWords are the attributes the subset compiles (Phase 120's A.2), with
// the storage classes and scopes this phase lays out (A.8).
var subsetWords = map[string]bool{
	"FIXED": true, "BINARY": true, "DECIMAL": true, "FLOAT": true, "CHARACTER": true, "AUTOMATIC": true, "INITIAL": true,
	"STATIC": true, "INTERNAL": true, "EXTERNAL": true, "GLOBALDEF": true, "GLOBALREF": true,
	"READONLY": true, "VALUE": true, "VARYING": true, "BIT": true, "ALIGNED": true,
	"UNALIGNED": true, "NONVARYING": true,
	"PICTURE": true, "LABEL": true, "VARIABLE": true, "ENTRY": true, "RETURNS": true, "OPTIONS": true,
	"POINTER": true, "BASED": true, "OFFSET": true, "AREA": true, "CONTROLLED": true,
	"DEFINED": true, "POSITION": true,
	"FILE": true, "STREAM": true, "RECORD": true, "INPUT": true, "OUTPUT": true, "UPDATE": true,
	"PRINT": true, "SEQUENTIAL": true, "DIRECT": true, "KEYED": true, "ENVIRONMENT": true,
	"CONDITION": true, "COMPLEX": true, "REAL": true,
}

// attributes gives a variable its type from its completed set: an
// arithmetic type (arithmeticType), CHARACTER(n) [VARYING], or BIT(n)
// [ALIGNED], with a constant length;
// AUTOMATIC; and INITIAL, read later. Any other word written is NOTIMPL,
// naming it, as is a length the program computes. A set reported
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
	case (set.Data == CharacterData && !set.Varying || set.Data == AreaData) && isRefer(set.Extent):
		// REFER (10.2.2.2): a based structure's member, its length its
		// object's (refer.go).
		if sym.Member == nil || sym.Member.Major.Attributes == nil || sym.Member.Major.Attributes.Storage != BasedStorage {
			a.report("REFERUSE", set.Extent.Position(), sym.Name)

			sym.broken = true

			break
		}

		sym.Type = starChar
		if set.Data == AreaData {
			sym.Type = Type{Kind: AreaValue, Star: true}
		}

		sym.Refer = &Refer{Element: set.Extent.(*ast.Refer).Value}
	case isRefer(set.Extent):
		a.notImpl(set.Extent.Position(), "REFER of a "+map[bool]string{true: "VARYING string", false: "bit string"}[set.Varying])

		sym.broken = true
	case set.Data == CharacterData && !set.Varying && (set.StarExtent ||
		set.RunTimeExtent && (set.Storage == AutomaticStorage || set.Storage == BasedStorage ||
			set.Storage == ControlledStorage) && sym.Member == nil || set.RunTimeExtent && automaticMember(sym)):
		// A CHARACTER(*) parameter, or an AUTOMATIC CHARACTER(n) with n an
		// expression, evaluated at block entry (Phase 125's A.7), a member
		// of an AUTOMATIC structure too (sized.go); a BASED one, evaluated
		// at each reference and at ALLOCATE (Phase 126's A.3); a
		// CONTROLLED one, at ALLOCATE and kept with the generation (A.6).
		sym.Type = starChar
		if set.RunTimeExtent {
			sym.ExtentAST = set.Extent
		}
	case set.Data == CharacterData && set.Varying && set.StarExtent && set.Bounds == nil:
		// A CHARACTER(*) VARYING parameter: its argument's VARYING string,
		// by a class VS descriptor (A.11).
		sym.Type = starVarying
	case set.Data == BitData && set.StarExtent && set.Bounds == nil:
		// A BIT(*) parameter: its argument's bit string, by a class UBS
		// descriptor, wherever in a byte it starts (A.11).
		sym.Type = starBits
	case set.StarExtent && (set.Data == CharacterData || set.Data == BitData):
		what := map[bool]string{true: "an array of BIT(*)", false: "an array of CHARACTER(*) VARYING"}[set.Data == BitData]
		a.notImpl(sym.Pos, what)

		sym.broken = true
	case (set.Data == CharacterData || set.Data == BitData) && set.RunTimeExtent && sym.Member != nil && !set.Varying &&
		set.Data == CharacterData && !automaticMember(sym):
		a.notImpl(set.Extent.Position(), "the string length of a member that isn't a constant, unless its structure is AUTOMATIC")

		sym.broken = true
	case (set.Data == CharacterData || set.Data == BitData) && set.RunTimeExtent:
		a.notImpl(set.Extent.Position(), "a string length that isn't a constant")

		sym.broken = true
	case set.Data == CharacterData && set.Varying:
		sym.Type = VaryingChar(set.Length)
	case set.Data == CharacterData:
		sym.Type = Char(set.Length)
	case set.Data == BitData:
		sym.Type = Bits(set.Length)
	case set.Data == LabelData:
		sym.Type = labelType
	case set.Data == PointerData:
		sym.Type = pointerType
	case set.Data == OffsetData:
		sym.Type = offsetType
	case set.Data == AreaData && set.RunTimeExtent && set.Bounds == nil &&
		(sym.Member == nil && (set.Storage == BasedStorage || set.Storage == AutomaticStorage) || automaticMember(sym)):
		// A BASED AREA(n) with n an expression: its size at ALLOCATE, as a
		// CHARACTER(N) BASED's; an AUTOMATIC one, at block entry, as an
		// AUTOMATIC CHARACTER(N)'s, made empty then (9.5.1.2), a member of
		// an AUTOMATIC structure too (sized.go).
		sym.Type = Type{Kind: AreaValue, Star: true}
		sym.ExtentAST = set.Extent
	case set.Data == AreaData && set.StarExtent && set.Bounds == nil:
		// An AREA(*) parameter: its argument's area, by a descriptor whose
		// DSC$W_LENGTH is the area's extent, as the User's Manual's
		// ALLOCATE_IN_AREA reads it; its slot holds the area's address and
		// that extent, as a BASED AREA(n)'s place does.
		sym.Type = Type{Kind: AreaValue, Star: true}
	case set.Data == AreaData && set.StarExtent:
		a.notImpl(sym.Pos, "an array of AREA(*)")

		sym.broken = true
	case set.Data == AreaData && set.RunTimeExtent:
		a.notImpl(sym.Pos, "an AREA whose extent isn't a constant, unless it is an AUTOMATIC or BASED scalar")

		sym.broken = true
	case set.Data == AreaData:
		sym.Type = Type{Kind: AreaValue, Length: set.Length}
	case set.Data == FileData:
		sym.Type = fileType
		a.checkDeclaredEnvironment(sym, set)
	case set.Data == ConditionData:
		sym.Type = Binary(MaxBinary) // its condition value, a longword
	case set.Data == EntryData:
		sym.Type = entryType
		sym.Sig = a.declaredSig(sym, set)
	case set.Data == PictureData:
		pic, err := picture.Parse(set.Picture)
		if err != nil {
			a.report(err.Ident, set.PicturePos, set.Picture, err.Rule)

			sym.broken = true

			break
		}

		sym.Type = PictureOf(pic)
	default:
		sym.Type = a.arithmeticType(set)
	}

	if sym.broken {
		sym.Type = invalid
	}
}

// arithmeticType is the Type of a completed arithmetic attribute set:
// FIXED BINARY(p,q), FIXED DECIMAL(p,q), or FLOAT BINARY or DECIMAL(p) in
// Table 8-3's format; with COMPLEX, the complex type of those parts.
func (a *analyzer) arithmeticType(set *Attributes) Type {
	if set.Complex {
		real := *set
		real.Complex = false

		return ComplexOf(a.arithmeticType(&real))
	}

	switch {
	case set.Scale == FloatScale && set.Base == BinaryBase:
		return Float(FloatBinary, set.Digits, a.gFloat)
	case set.Scale == FloatScale:
		return Float(FloatDecimal, set.Digits, a.gFloat)
	case set.Base == DecimalBase:
		return Fixed(FixedDecimal, set.Digits, set.Factor)
	}

	return Fixed(FixedBinary, set.Digits, set.Factor)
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
		if sym.Class == Variable && !sym.broken && !sym.Parameter && sym.Home() == FrameHome {
			vars = append(vars, sym)
		}
	}

	slices.SortStableFunc(vars, func(x, y *Symbol) int {
		return y.Type.Align() - x.Type.Align()
	})

	// A block with ON statements has its ON-unit table at the top of its
	// frame, where PLIGRTL's handler finds it (conditions.go).
	size := block.OnTableSize()

	// An array is aligned as its elements are, and takes them all; a
	// structure, whose size needn't be a multiple of its alignment, may
	// leave a gap below it.
	for _, sym := range vars {
		align := sym.Type.Align()
		if sym.Array != nil && sym.Array.Dynamic {
			align = 4 // its slot holds an address
		}

		size = (size + sym.Size() + align - 1) / align * align
		sym.Offset = -size
	}

	block.FrameSize = (size + 3) &^ 3
}
