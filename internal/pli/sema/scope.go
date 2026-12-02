package sema

import (
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// Blocks and scope (PHASE-121's A.4).
//
// A compilation is a tree of blocks: the file block, holding what is
// declared outside every procedure, around the external procedures, each
// around its internal procedures and begin blocks. Every block is a scope.
// Sema builds the whole tree, and reads every block's declarations, before
// it looks at any statement (buildBlock), since a declaration applies to its
// whole block wherever it stands (11.2), and a statement may name a
// procedure written after it. Then a name is the declaration of the nearest
// block around its use that declares it (Block.Find).
//
// Some names are declared by where they stand rather than by a DECLARE
// (the 1983 manual's contextual declarations, A.4; "The review", question
// 3): a statement's label is a label constant of its block, PART(1): makes
// PART a label array; a procedure's name, and each of its ENTRY statements'
// labels, is an entry constant of the block around the procedure (the file
// block for an external one, 13.1.1.1); SYSIN and SYSPRINT, used where a
// file is wanted, are file constants of the file block (16.1.1); and a
// built-in's name, used undeclared before an argument list, is that
// built-in (13.1.5). Any other name used undeclared is FIXED BINARY(31)
// AUTOMATIC with a warning (11.1.1), declared in its external procedure's
// block; an undeclared name called, or given arguments, is an error, since
// an entry must be declared (13.2).

// newBlock makes a block inside parent (nil for the file block).
func (a *analyzer) newBlock(kind BlockKind, name string, pos source.Pos, parent *Block) *Block {
	b := &Block{Kind: kind, Name: name, Pos: pos, Parent: parent, names: map[string]*Symbol{}, members: map[string][]*Symbol{}}
	if parent != nil {
		parent.Blocks = append(parent.Blocks, b)
	}

	return b
}

// buildBlock makes the block for a procedure or begin block written inside
// parent, and reads its declarations and those of the blocks in it. The
// block's own name is its parent's business (entryConstants, label).
func (a *analyzer) buildBlock(src *ast.Block, parent *Block) *Block {
	kind := ProcedureBlock
	if src.Kind == ast.Begin {
		kind = BeginBlock
	}

	block := a.newBlock(kind, src.Label, src.Pos, parent)
	a.blocks[src] = block

	if len(src.Returns) > 0 {
		block.returns, block.returnsPos = src.Returns, src.Returns[0].Pos
	}

	if src.End != nil {
		block.EndPos = src.End.Pos
	}

	outer := a.block
	a.block = block

	a.declarations(src.Body)

	if kind == ProcedureBlock {
		block.Params = a.parameters(src.Params)
		a.entryPoints(src, block)
	}

	a.block = outer

	return block
}

// entryConstants declares a procedure's entry constants in the block
// around it: the procedure's name and each of its ENTRY statements' labels
// (13.1.1.1). Those of an external procedure are EXTERNAL.
func (a *analyzer) entryConstants(src *ast.Block, in *Block) {
	external := in.Kind == FileBlock

	a.entryConstant(src.Label, src.LabelPos, in, external)

	walkStatements(src.Body, func(s ast.Stmt) {
		if e, ok := s.(*ast.Entry); ok && e.Label != "" {
			a.entryConstant(e.Label, e.LabelPos, in, external)
		}
	})
}

// entryConstant declares one entry constant.
func (a *analyzer) entryConstant(name string, pos source.Pos, in *Block, external bool) {
	if name == "" {
		return
	}

	sym := &Symbol{Name: name, Class: Entry, Pos: pos, External: external}

	if old := in.names[name]; old != nil {
		a.clash(old, sym)

		// A DECLARE of the procedure's name gives way to the procedure, so
		// that its calls aren't reported again.
		if old.Attributes != nil && old.Class != Entry {
			a.replace(in, old, sym)
		}

		return
	}

	a.declareIn(in, sym)
	a.external(sym)
}

// walkStatements calls visit on each statement of a block's body and on
// those nested in its groups (DO, SELECT, an IF's actions, a statement the
// parser couldn't read), but not those of the blocks nested in it.
func walkStatements(stmts []ast.Stmt, visit func(ast.Stmt)) {
	for _, s := range stmts {
		visit(s)

		switch s := s.(type) {
		case *ast.Do:
			walkStatements(s.Body, visit)
		case *ast.Bad:
			walkStatements(s.Body, visit)
		case *ast.If:
			walkStatements([]ast.Stmt{s.Then}, visit)

			if s.Else != nil {
				walkStatements([]ast.Stmt{s.Else}, visit)
			}
		case *ast.Select:
			for _, w := range s.Whens {
				walkStatements([]ast.Stmt{w.Action}, visit)
			}

			if s.Otherwise != nil {
				walkStatements([]ast.Stmt{s.Otherwise.Action}, visit)
			}
		case *ast.On:
			if s.Unit != nil {
				walkStatements([]ast.Stmt{s.Unit}, visit)
			}
		}
	}
}

// parameters declares a procedure's parameters in its block, in order
// (Block.Params): a parameter the block declares is marked one, and one it
// doesn't is FIXED BINARY(31) with a warning (11.1.1's default,
// unconfirmed for parameters).
func (a *analyzer) parameters(params []*ast.Name) []*Symbol {
	var list []*Symbol

	for _, p := range params {
		sym := a.block.names[p.Name]

		switch {
		case sym == nil:
			sym = &Symbol{Name: p.Name, Class: Variable, Pos: p.Pos, Type: Binary(MaxBinary), Implicit: true}
			a.declare(sym)
			a.report("PARAMIMPLICIT", p.Pos, p.Name)
		case sym.Class == Entry && sym.Declared != nil && sym.Declared.Data == EntryData:
			// A parameter declared ENTRY is an entry variable: its
			// argument's value (13.2.1).
			sym.Class, sym.External = Variable, false
			sym.Declared.Variable = true
		case sym.Class != Variable:
			a.report("NOTPARAM", p.Pos, p.Name, sym.describe())

			continue
		}

		sym.Parameter = true
		list = append(list, sym)
	}

	return list
}

// declareIn adds a symbol to a block.
func (a *analyzer) declareIn(in *Block, sym *Symbol) {
	sym.Block = in
	in.names[sym.Name] = sym
	in.Symbols = append(in.Symbols, sym)
}

// replace puts sym in old's place in a block.
func (a *analyzer) replace(in *Block, old, sym *Symbol) {
	old.broken = true
	sym.Block = in
	in.names[sym.Name] = sym

	for i, s := range in.Symbols {
		if s == old {
			in.Symbols[i] = sym
		}
	}

	a.external(sym)
}

// declare adds a symbol to the block being read.
func (a *analyzer) declare(sym *Symbol) {
	a.declareIn(a.block, sym)
}

// clash reports a second declaration of a name in one block (11.2): two
// labels, a label and a variable, or a DECLARE of an internal procedure's
// name in the block containing it (13.1.8.1). A DECLARE of an external
// procedure's name outside every procedure, as an entry, is that entry
// declared again, and no clash.
func (a *analyzer) clash(old, sym *Symbol) {
	procedure := func(s *Symbol) bool { return s.Class == Entry && s.Attributes == nil }

	switch {
	case old.Class == Entry && sym.Class == Entry && sym.Attributes != nil && old.Block.Kind == FileBlock:
		return
	case procedure(old) && sym.Attributes != nil:
		a.report("ENTRYDECL", sym.Pos, sym.Name, old.Pos.Line.Number)
	case procedure(sym) && old.Attributes != nil:
		a.report("ENTRYDECL", old.Pos, sym.Name, sym.Pos.Line.Number)
	case old.Class == Label || sym.Class == Label:
		a.report("DUPLABEL", sym.Pos, sym.Name, old.Pos.Line.Number)
	default:
		a.report("DUPDECL", sym.Pos, sym.Name, old.Pos.Line.Number)
	}
}

// external enters an EXTERNAL name in the compilation's table (A.4): the
// first declaration of the name is kept, and each later one must declare
// the same kind of thing. Whether their attributes agree in full is
// agreeExternals', once every set is complete.
func (a *analyzer) external(sym *Symbol) {
	if !sym.External {
		return
	}

	a.externalDecls[sym.Name] = append(a.externalDecls[sym.Name], sym)

	first := a.externals[sym.Name]
	if first == nil {
		a.externals[sym.Name] = sym
		a.externalOrder = append(a.externalOrder, sym.Name)

		return
	}

	if first.Class != sym.Class {
		a.report("EXTDIFFER", sym.Pos, sym.Name, first.describe(), first.Pos.Line.Number, sym.describe())
	}
}

// label declares a statement's label in the block being read: a label
// constant (7.2.1), or an element of a label array constant (14.6.1). An
// ENTRY statement's label is an entry constant, declared with its
// procedure's (entryConstants), and a block's label is its parent's
// (blockName).
func (a *analyzer) label(s ast.Stmt) {
	base := s.Base()

	switch s.(type) {
	case *ast.Entry, *ast.BlockStmt:
		return
	}

	if base.Label == "" {
		return
	}

	old := a.block.names[base.Label]

	if base.LabelSubscript != nil {
		if _, isFormat := s.(*ast.Format); isFormat {
			a.report("LABELSUB", base.LabelPos, "a FORMAT")

			return
		}

		a.labelElement(base, old)

		return
	}

	sym := &Symbol{Name: base.Label, Class: Label, Pos: base.LabelPos}

	if old != nil {
		a.clash(old, sym)

		return
	}

	a.declare(sym)

	if f, isFormat := s.(*ast.Format); isFormat {
		a.formats[sym] = f
	}
}

// labelElement declares PART(n): as an element of the label array PART,
// its bounds those written (14.6.1). The subscript is an integer constant,
// perhaps signed.
func (a *analyzer) labelElement(base *ast.StmtBase, old *Symbol) {
	n, ok := labelSubscript(base.LabelSubscript)
	if !ok {
		a.report("BADLABELSUB", base.LabelSubscript.Position())

		return
	}

	if old == nil {
		a.declare(&Symbol{Name: base.Label, Class: Label, Pos: base.LabelPos, Subscripts: []int64{n}})

		return
	}

	if old.Class != Label || old.Subscripts == nil {
		a.clash(old, &Symbol{Name: base.Label, Class: Label, Pos: base.LabelPos})

		return
	}

	for _, m := range old.Subscripts {
		if m == n {
			a.report("DUPLABELELEM", base.LabelPos, base.Label, n)

			return
		}
	}

	old.Subscripts = append(old.Subscripts, n)
}

// labelSubscript is a label's subscript, an integer constant (14.6.1; a
// %REPLACE name is one by the time sema sees it).
func labelSubscript(e ast.Expr) (int64, bool) {
	n, ok := e.(*ast.Number)
	if !ok || n.Token.Kind != lex.Number {
		return 0, false
	}

	v, ok := smallInteger(n.Token.Value, n.Token.Scale)

	return int64(v), ok
}

// blockName declares the name a nested block gives the block around it: an
// internal procedure's entry constants, or a begin block's label constant.
// A PROCEDURE statement's label takes no subscript (14.6.1).
func (a *analyzer) blockName(s *ast.BlockStmt) {
	if s.LabelSubscript != nil {
		if s.Block.Kind == ast.Procedure {
			a.report("LABELSUB", s.LabelPos, "a PROCEDURE")
		} else {
			a.label(&ast.Null{StmtBase: s.StmtBase})
		}

		return
	}

	if s.Block.Kind == ast.Procedure {
		a.entryConstants(s.Block, a.block)

		return
	}

	a.label(&ast.Null{StmtBase: s.StmtBase})
}

// find returns the symbol a name means where it is used, or nil if no
// block around the use declares it: a block's own name, or a structure
// member the name alone identifies (10.2.3). A name that could be either
// of two members is reported, and is a broken variable.
func (a *analyzer) find(name *ast.Name) *Symbol {
	return a.resolve([]string{name.Name}, name.Pos)
}

// lookup returns the symbol a name in an expression refers to. A name no
// block declares is declared now in the external procedure's block, FIXED
// BINARY(31) AUTOMATIC, with a warning (11.1.1). nil means the name was
// reported.
func (a *analyzer) lookup(name *ast.Name) *Symbol {
	if sym := a.find(name); sym != nil {
		return sym
	}

	sym := &Symbol{Name: name.Name, Class: Variable, Pos: name.Pos, Type: Binary(MaxBinary), Implicit: true}
	a.declareIn(a.outer, sym)
	a.report("IMPLICIT", name.Pos, name.Name)

	kind := RefUsed
	if a.assigning {
		kind, a.assigning = RefAssigned, false
	}

	sym.note(name.Pos, kind)

	return a.initialUse(sym, name.Pos)
}

// fileRef finds the file a name refers to where a file is wanted (a FILE
// option, a file's condition): a declared file constant or variable, or
// SYSIN or SYSPRINT, which need no declaration (16.1.1) and become file
// constants of the file block on first use. ok is false if it was
// reported.
func (a *analyzer) fileRef(name *ast.Name) (*Symbol, bool) {
	sym := a.find(name)

	switch {
	case sym == nil && (name.Name == "SYSIN" || name.Name == "SYSPRINT"):
		sym = &Symbol{Name: name.Name, Class: File, Pos: name.Pos, Contextual: true, External: true}
		a.declareIn(a.file, sym)
		a.external(sym)
	case sym == nil:
		a.report("FILEUNDECL", name.Pos, name.Name)

		return nil, false
	case sym.broken:
		return nil, false
	case sym.Class != File && !isData(sym, FileData):
		a.report("NOTFILE", name.Pos, name.Name, sym.describe())

		return nil, false
	}

	return sym, true
}

// isData reports whether a symbol was declared with a data type: a FILE
// variable, an ENTRY variable.
func isData(sym *Symbol, data DataType) bool {
	return sym.Attributes != nil && sym.Attributes.Data == data
}

// builtin declares a built-in's name, used undeclared, in the external
// procedure's block, as IBM's contextual declaration puts it, so later uses
// of the name mean the built-in too.
func (a *analyzer) builtin(name *ast.Name) *Symbol {
	sym := &Symbol{Name: name.Name, Class: Builtin, Pos: name.Pos, Contextual: true}
	a.declareIn(a.outer, sym)

	return sym
}

// apply types a reference with arguments, X(...): an array element
// (arrays.go's element), a function reference, or a built-in's (13.1.5).
// An element and the arithmetic built-ins (builtinarith.go) compile; the
// others are reported, as NOTIMPL naming them or as an error, and their
// arguments aren't looked at.
func (a *analyzer) apply(e *ast.Apply) Expr {
	fn, isName := e.Fn.(*ast.Name)
	if !isName {
		a.notImpl(e.Position(), "a reference with arguments")

		return &broken{pos: e.Position()}
	}

	sym := a.find(fn)

	if sym == nil {
		switch builtins[fn.Name] {
		case builtinFunction:
			sym = a.builtin(fn)
		case builtinSubroutine:
			a.report("BUILTINCALL", fn.Pos, fn.Name)

			return &broken{pos: fn.Pos}
		default:
			a.report("UNDECLAPPLY", fn.Pos, fn.Name)

			return &broken{pos: fn.Pos}
		}
	}

	switch {
	case sym.Class == Variable && (sym.Member != nil || (sym.Attributes != nil && sym.Attributes.Dims != nil)):
		parts, _ := flatten(e)

		return a.variableRef(sym, parts)
	case sym.broken:
	case sym.Class == Builtin && builtins[sym.Name] == builtinSubroutine:
		a.report("BUILTINCALL", fn.Pos, fn.Name)
	case sym.Class == Builtin && sym.Name == "DESCRIPTOR":
		a.report("DESCUSE", fn.Pos)
	case sym.Class == Builtin:
		if value, ok := a.builtinValue(sym.Name, fn.Pos, e.Args); ok {
			return value
		}

		a.notImpl(fn.Pos, "the built-in function "+fn.Name)
	case sym.Class == Entry || sym.Class == Variable && sym.Type.Kind == EntryValue:
		return a.functionRef(sym, fn, e.Args, e.Position())
	case isData(sym, EntryData):
		a.notImpl(e.Position(), "a function reference through an array of entries, "+fn.Name+"(...)")
	case sym.Class == Variable:
		a.report("NOTARRAY", fn.Pos, sym.QualifiedName())
	case sym.Class == Label && sym.Subscripts != nil && len(e.Args) == 1:
		// An element of a label array, as a value (14.6.1): a constant
		// subscript's now, a computed one's when the program runs.
		index := a.integer(a.expr(e.Args[0]))
		if k, ok := intConst(index); ok {
			return a.labelConst(sym, fn.Pos, k, true)
		}

		if index.Type().Kind != Invalid {
			return a.computedLabelElement(sym, fn.Pos, index)
		}
	default:
		a.notImpl(e.Position(), "a reference with arguments, "+fn.Name+"(...)")
	}

	return &broken{pos: fn.Pos}
}

// linkProcedures gives each internal procedure's entry constant in the
// tree its block (Symbol.Proc), before any statement is analyzed, so a
// CALL may come before the procedure.
func linkProcedures(b *Block) {
	for _, nb := range b.Blocks {
		if nb.Kind == ProcedureBlock && nb.Name != "" {
			if sym := b.names[nb.Name]; sym != nil && sym.Class == Entry {
				sym.Proc = nb
			}

			for _, ep := range nb.Entries {
				if sym := b.names[ep.Name]; sym != nil && sym.Class == Entry {
					sym.Proc, sym.Entry = nb, ep
				}
			}
		}

		linkProcedures(nb)
	}
}

// callStmt analyzes a CALL statement (13.1.4): of an internal procedure
// or one of its ENTRY statements' entry points, an external procedure, or
// an entry value, but not of a function (NOTSUBROUT). Its arguments are
// matched to the callee's parameters.
func (a *analyzer) callStmt(base StmtBase, s *ast.Call) Stmt {
	if !a.call(s) {
		return nil
	}

	target := s.Target
	apply, hasArgs := target.(*ast.Apply)

	if hasArgs {
		target = apply.Fn
	}

	// CALL E(I)(...), E an array of entry variables: the element, then
	// its arguments.
	if inner, ok := target.(*ast.Apply); ok {
		if name, isName := inner.Fn.(*ast.Name); isName {
			if sym := a.find(name); isEntryArray(sym) {
				return a.callElement(base, sym, name, inner, apply.Args)
			}
		}
	}

	name, ok := target.(*ast.Name)
	if !ok {
		if !hasArgs {
			return a.callReference(base, target, nil)
		}

		// CALL T.G(2), G an array: the list is G's subscripts, as with
		// CALL E(1) (callElement); else it is the arguments.
		if a.subscriptsLeft(target) {
			return a.callReference(base, s.Target, nil)
		}

		return a.callReference(base, target, apply.Args)
	}

	sym := a.find(name)
	if sym == nil || sym.broken {
		return nil
	}

	// CALL E(I): the element, with no arguments.
	if hasArgs && isEntryArray(sym) {
		return a.callElement(base, sym, name, apply, nil)
	}

	if sym.Class == Builtin && sym.Name == "RESIGNAL" {
		return a.resignal(base, name, apply)
	}

	if sym.Class == Builtin {
		return a.fileBuiltin(base, name, apply)
	}

	callee, ok := a.calleeOf(sym, name)
	if !ok {
		return nil
	}

	if callee.Sig.Written {
		a.report("NOTSUBROUT", name.Pos, name.Name)

		return nil
	}

	var written []ast.Expr
	if hasArgs {
		written = apply.Args
	}

	args, good := a.arguments(name.Name, name.Pos, callee.Sig, written)
	if !good {
		return nil
	}

	return &Call{StmtBase: base, Callee: callee, Args: args}
}

// callElement is CALL of an element of an array of entry variables, sym,
// written as element, with the written arguments.
func (a *analyzer) callElement(base StmtBase, sym *Symbol, name *ast.Name, element *ast.Apply, written []ast.Expr) Stmt {
	callee, ok := a.entryElement(sym, element)
	if !ok {
		return nil
	}

	if callee.Sig.Written {
		a.report("NOTSUBROUT", name.Pos, name.Name)

		return nil
	}

	args, good := a.arguments(name.Name, name.Pos, callee.Sig, written)
	if !good {
		return nil
	}

	return &Call{StmtBase: base, Callee: callee, Args: args}
}

// callReference is CALL of a qualified reference, S.E or S.E(...), E an
// ENTRY VARIABLE member of a structure (13.1.4): the member's value is the
// entry called, its declaration's descriptors its parameters (written its
// arguments).
func (a *analyzer) callReference(base StmtBase, target ast.Expr, written []ast.Expr) Stmt {
	value := a.expr(target)

	var sym *Symbol

	switch v := value.(type) {
	case *Ref:
		sym = v.Sym
	case *Elem:
		sym = v.Sym
	}

	switch t := value.Type(); {
	case t.Kind == Invalid:
		return nil
	case t.Kind != EntryValue || sym == nil:
		a.report("NOTENTRY", value.Position(), describeRef(value), "a "+t.String()+" value")

		return nil
	}

	sig := sym.Sig
	if sig == nil {
		sig = &Signature{}
	}

	if sig.Written {
		a.report("NOTSUBROUT", value.Position(), sym.QualifiedName())

		return nil
	}

	args, good := a.arguments(sym.QualifiedName(), value.Position(), sig, written)
	if !good {
		return nil
	}

	return &Call{StmtBase: base, Callee: Callee{Value: value, Sig: sig}, Args: args}
}

// call judges a CALL statement's entry: a declared entry, constant or
// variable (13.2 requires the declaration), or a built-in subroutine
// (16.4, 15.x's RESIGNAL). It reports whether the statement may go on to be
// reported NOTIMPL, that is, whether it was right.
func (a *analyzer) call(s *ast.Call) bool {
	target := s.Target
	if apply, ok := target.(*ast.Apply); ok {
		target = apply.Fn
	}

	if apply, ok := target.(*ast.Apply); ok {
		target = apply.Fn // E(I)(...)'s E
	}

	name, isName := target.(*ast.Name)
	if !isName {
		return true
	}

	sym := a.find(name)

	if sym == nil {
		switch builtins[name.Name] {
		case builtinSubroutine:
			sym = a.builtin(name)
		case builtinFunction:
			a.report("BUILTINFUNC", name.Pos, name.Name)

			return false
		default:
			a.report("UNDECLCALL", name.Pos, name.Name)

			return false
		}
	}

	switch {
	case sym.broken:
		return true
	case sym.Class == Builtin && builtins[sym.Name] == builtinFunction:
		a.report("BUILTINFUNC", name.Pos, name.Name)

		return false
	case sym.Class == Builtin:
		return true
	case sym.Class != Entry && !isData(sym, EntryData):
		a.report("NOTENTRY", name.Pos, name.Name, sym.describe())

		return false
	}

	return true
}

// pendingBased is a BASED variable's pointer, looked up once every
// declaration has been read, in the variable's block.
type pendingBased struct {
	block   *Block
	locator ast.Expr
}

// checkLocator checks that BASED's pointer, when it is a plain name, is
// declared: the 1983 manual makes no declaration of it by its use ("The
// review", question 3), so an undeclared one would be FIXED BINARY(31), no
// pointer at all.
func (a *analyzer) checkLocator(p pendingBased) {
	name, ok := p.locator.(*ast.Name)
	if !ok {
		return
	}

	if sym, ambiguous := p.block.Resolve([]string{name.Name}); sym != nil || ambiguous != nil {
		return
	}

	a.report("NOPOINTER", name.Pos, name.Name)
}

// entryBarred is where an ENTRY statement can't stand, for ENTRYPLACE:
// in a begin block, an ON-unit, a SELECT group, or a DO group that repeats
// (13.1.1.1); "" if it may stand here.
func (a *analyzer) entryBarred() string {
	switch {
	case a.inBegin:
		return "a BEGIN block"
	case a.loops > 0:
		return "a DO group that repeats"
	}

	return ""
}

// describeRef names a reference for a message: its symbol's qualified
// name, or "this reference".
func describeRef(e Expr) string {
	switch v := e.(type) {
	case *Ref:
		return v.Sym.QualifiedName()
	case *Elem:
		return v.Sym.QualifiedName() + "(...)"
	}

	return "this reference"
}

// subscriptsLeft reports whether the qualified reference target names an
// array, with fewer subscripts written in it than the array has
// dimensions, its own and its parents': CALL T.G(2)'s (2) then completes
// them.
func (a *analyzer) subscriptsLeft(target ast.Expr) bool {
	parts, ok := flatten(target)
	if !ok {
		return false
	}

	sym, ambiguous := a.block.Resolve(partNames(parts))
	if sym == nil || ambiguous != nil {
		return false
	}

	rank := 0

	for up := sym; up != nil; {
		if up.Attributes != nil {
			rank += len(up.Attributes.Dims)
		}

		if up.Member == nil {
			break
		}

		up = up.Member.Parent
	}

	written := 0
	for _, p := range parts {
		written += len(p.args)
	}

	return written < rank
}
