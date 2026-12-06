package sema

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/source"
)

// Analyze checks the syntax tree of a compilation and returns its typed
// form, reporting what is wrong or not implemented to messages. It goes on
// after every error, so that one compilation reports as many as it can;
// the Program is for later passes only if nothing worse than a warning was
// reported.
//
// It builds the tree of blocks and reads every declaration first (scope.go),
// then analyzes each external procedure's statements, then lays out the
// frames.
func Analyze(file *ast.File, messages *diag.List) *Program {
	return AnalyzeWith(file, messages, Options{})
}

// Options are the PLI command's qualifiers semantic analysis follows.
type Options struct {
	// GFloat is /G_FLOAT: FLOAT BINARY(25) to (53) and FLOAT DECIMAL(8) to
	// (15) are G_floating, not D_floating, and H_floating is possible
	// (Table 8-3).
	GFloat bool
}

// AnalyzeWith is Analyze under the command's options.
func AnalyzeWith(file *ast.File, messages *diag.List, opts Options) *Program {
	a := &analyzer{
		parens:        file.Parenthesized,
		gFloat:        opts.GFloat,
		messages:      messages,
		externals:     map[string]*Symbol{},
		externalDecls: map[string][]*Symbol{},
		blocks:        map[*ast.Block]*Block{},
		entryStmts:    map[*ast.Entry]*EntryPoint{},
		likes:         map[*Symbol]likeState{},
		reported:      map[string]bool{},
		formats:       map[*Symbol]*ast.Format{},
		formatDone:    map[*ast.Format]formatResult{},
	}

	a.file = a.newBlock(FileBlock, "", source.Pos{}, nil)
	prog := &Program{File: a.file}

	// The external procedures' names first, so that a declaration outside
	// them that names one is known to declare that entry.
	for _, b := range file.Procedures {
		a.entryConstants(b, a.file)
	}

	a.block = a.file
	for _, s := range file.Outside {
		if d, ok := s.(*ast.Declare); ok {
			a.declareStmt(d)
		}
	}

	for _, b := range file.Procedures {
		prog.Procedures = append(prog.Procedures, a.buildBlock(b, a.file))
	}

	a.expandLikes(a.file)

	a.settleTree(a.file)

	a.agreeExternals()

	for _, p := range a.initials {
		a.block, a.outer = p.sym.Block, externalOf(p.sym.Block)
		a.initial(p.sym, p.attr)
	}

	a.declaredEnvironments()

	a.checkValues()

	for _, p := range a.based {
		a.checkLocator(p)
	}

	linkProcedures(a.file)

	// A BASED array declared outside every procedure whose bounds are
	// expressions has them analyzed in the file's scope, as a procedure's
	// are in its own (extents), before any statement uses the array.
	a.block, a.outer = a.file, a.file
	a.dynamicBounds(a.file)

	for _, b := range file.Procedures {
		a.procedure(b)
	}

	a.checkLinks()
	a.checkEstablish()

	// What stands outside every procedure is reported last: most often it
	// follows the program, a statement after its END.
	for _, s := range file.Outside {
		a.outside(s)
	}

	a.layoutAll(a.file)

	return prog
}

// analyzer is one compilation's analysis: where messages go, the blocks,
// and where the analysis stands.
type analyzer struct {
	messages *diag.List

	// formats are the FORMAT statements by their labels' symbols, and
	// formatDone each one's items once analyzed (format.go).
	formats    map[*Symbol]*ast.Format
	formatDone map[*ast.Format]formatResult

	// parens are the expressions written in parentheses of their own.
	parens map[ast.Expr]bool

	// dos are the DO groups around the statement being analyzed, in its
	// block, innermost last: what a LEAVE may leave.
	dos []*Do

	// stackOK is set while a statement is analyzed whose code can give
	// back the room of a string made on the stack (Phase 124's A.8), one
	// whose length is known only when the program runs: an assignment, a
	// PUT or GET, a CALL, a RETURN, and a test (test). stackUsed counts
	// the strings it allowed, so that a test can tell whether it made any.
	stackOK   bool
	stackUsed int

	// arrayCtx is the array expression being analyzed (arrayexpr.go), nil
	// outside one, and arrayLoops counts the loops made, each of which
	// takes its own Held parts.
	arrayCtx   *arrayCtx
	arrayLoops int

	// gFloat is /G_FLOAT (Options).
	gFloat bool

	// assigning is set while a target's reference is resolved: the
	// reference is recorded as an assignment (Symbol.Mentions).
	assigning bool

	// file is the file block; block is the block being read or analyzed,
	// and outer the external procedure it is in, where a name used
	// undeclared is declared (11.1.1).
	file, block, outer *Block

	// blocks are the blocks made for the syntax tree's.
	blocks map[*ast.Block]*Block

	// areaHint is the area of the OFFSET variable an assignment's value
	// is being converted for, nil otherwise (convertTo).
	areaHint Expr

	// entryStmts are the entry points made for the ENTRY statements;
	// linkChecks the internal procedures' entry constants passed by value,
	// for checkLinks.
	entryStmts map[*ast.Entry]*EntryPoint
	linkChecks []*EntryConst

	// establishes are the calls of LIB$ESTABLISH and LIB$REVERT, each
	// with the block it stands in, judged once every block's ON
	// statements are counted (checkEstablish).
	establishes []establishCall

	// externals are the EXTERNAL names of the compilation, each its first
	// declaration (A.4); externalDecls every declaration of each, in the
	// order settled, and externalOrder the names in the order first seen,
	// for agreeExternals.
	externals     map[string]*Symbol
	externalDecls map[string][]*Symbol
	externalOrder []string

	// likes is how far each structure name's LIKE has been expanded.
	likes map[*Symbol]likeState

	// reported are the messages reported, so that one about a member
	// copied by LIKE, at the original's place, isn't reported twice.
	reported map[string]bool

	// initials and based are the INITIAL attributes and BASED pointers
	// read once every declaration has been.
	initials []pendingInitial

	// envs are the file constants' declared ENVIRONMENT lists, read once
	// every declaration has been (environment.go).
	envs []pendingEnv
	based    []pendingBased

	// values are the GLOBALDEF VALUE variables, whose INITIAL lists are
	// checked once read (checkValues).
	values []*Symbol

	// initialOf is the variable whose INITIAL list is being read, nil
	// otherwise: a name used there may not be of its block (initialUse).
	initialOf *Symbol

	// loops counts the DO groups around the statement being analyzed that
	// repeat (not a simple DO;), and inBegin is set inside a begin block:
	// in either an ENTRY statement can't stand (13.1.1.1).
	loops   int
	inBegin bool

	// inOnUnit is set inside an ON-unit, in it and in the begin blocks
	// in it, where RETURN can't stand (RETURNON).
	inOnUnit bool
}

// report records a message about pos.
func (a *analyzer) report(ident string, pos source.Pos, args ...any) {
	key := fmt.Sprint(ident, pos.Diag(), args)
	if a.reported[key] {
		return
	}

	a.reported[key] = true
	a.messages.Report(ident, pos.Diag(), args...)
}

// notImpl reports that what (a phrase: "the GOTO statement") isn't
// implemented yet.
func (a *analyzer) notImpl(pos source.Pos, what string) {
	a.report("NOTIMPL", pos, what)
}

// outside judges a statement the parser found outside every procedure:
// a declaration there was read into the file block (11.1.4); anything else
// is an error (7.1: a program is its procedures).
func (a *analyzer) outside(s ast.Stmt) {
	switch s.(type) {
	case *ast.Declare, *ast.Bad:
		// Read, or already reported.
	default:
		a.report("OUTSIDE", s.Base().Pos)
	}
}

// procedure analyzes an external procedure: its PROCEDURE statement's
// options, then its statements. Its declarations, and its blocks', were
// read before.
func (a *analyzer) procedure(b *ast.Block) {
	block := a.blocks[b]
	a.block, a.outer = block, block
	a.loops, a.inBegin, a.inOnUnit, a.dos = 0, false, false, nil

	for _, o := range b.Options {
		switch {
		case o.Name == "MAIN" && !o.Parens:
			block.Main = true
		case o.Name == "UNDERFLOW" && !o.Parens:
			block.Underflow = true
		default:
			a.notImpl(o.Pos, "OPTIONS("+o.Name+")")
		}
	}

	// A main procedure's value is its image's exit status (13.1.6), in
	// R0; one returned another way has no one to take it.
	if block.Main && block.HiddenResult() && block.Result != nil {
		a.report("MAINRETURNS", b.Pos, diag.Article(block.Result.Type.String()))
	}

	// RECURSIVE says a procedure may call itself, which every procedure
	// may: each activation has its own frame on the stack. It is read and
	// ignored, as PLI-MANUAL.md says.
	for _, o := range b.Others {
		if o.Name == "RECURSIVE" && o.Args == nil {
			continue
		}

		a.notImpl(o.Pos, "the PROCEDURE option "+o.Name)
	}

	a.extents(block)
	block.Body = a.statements(b.Body)
}

// nested analyzes the statements of a begin block or an internal
// procedure, and returns the begin block, which runs where it stands (an
// internal procedure runs where it is called).
func (a *analyzer) nested(s *ast.BlockStmt) *Block {
	block := a.blocks[s.Block]
	outer, loops, inBegin, inOnUnit, dos := a.block, a.loops, a.inBegin, a.inOnUnit, a.dos
	a.dos = nil // a LEAVE may leave only a DO of its own block

	if block.Kind == BeginBlock {
		a.inBegin = true
	} else {
		a.inBegin, a.loops, a.inOnUnit = false, 0, false
	}

	a.block = block
	a.extents(block)
	block.Body = a.statements(s.Block.Body)
	a.block, a.loops, a.inBegin, a.inOnUnit, a.dos = outer, loops, inBegin, inOnUnit, dos

	if block.Kind != BeginBlock {
		return nil
	}

	if s.Block.End != nil {
		block.EndPos = s.Block.End.Pos
	}

	return block
}

// settleTree completes the declared names' sets of a block and of every
// block in it, each block before those nested in it, so that the first
// declaration of an EXTERNAL name is the first written.
func (a *analyzer) settleTree(b *Block) {
	a.settleBlock(b)
	a.returnsOf(&b.Signature, b)
	a.entryReturns(b)

	for _, inner := range b.Blocks {
		a.settleTree(inner)
	}
}

// layoutAll lays out the frame of every block in the tree.
func (a *analyzer) layoutAll(b *Block) {
	if b.Kind != FileBlock {
		a.layout(b)
	}

	for _, inner := range b.Blocks {
		a.layoutAll(inner)
	}
}

// statements analyzes a list of statements, leaving out those that were
// wrong (reported) and the declarations (already read).
func (a *analyzer) statements(stmts []ast.Stmt) []Stmt {
	var out []Stmt

	for _, s := range stmts {
		if t := a.statement(s); t != nil {
			out = append(out, t)
		}
	}

	return out
}

// statement analyzes one statement; nil if it was reported or is a
// declaration.
func (a *analyzer) statement(s ast.Stmt) Stmt {
	src := s.Base()
	base := StmtBase{Pos: src.Pos, Label: src.Label}

	// A label array's element, PART(2):, is named as a GOTO names it.
	if src.LabelSubscript != nil {
		if k, ok := intConst(a.integer(a.expr(src.LabelSubscript))); ok {
			base.Label = elementName(src.Label, k)
		}
	}

	switch s := s.(type) {
	case *ast.Declare:
		return nil
	case *ast.Assign:
		a.stackOK = true
		defer func() { a.stackOK = false }()

		if s.Op != 0 {
			return a.compoundAssign(base, s)
		}

		return a.assign(base, s)
	case *ast.If:
		test, stacked := a.test(s.Test, "IF")
		stmt := &If{StmtBase: base, Test: test, TestStacked: stacked, Then: a.action(s.Then)}

		if s.Else != nil {
			stmt.Else = a.action(s.Else)
		}

		if test.Type().Kind == Invalid {
			return nil
		}

		return stmt
	case *ast.Do:
		return a.do(base, s)
	case *ast.Leave:
		return a.leave(base, s)
	case *ast.Goto:
		return a.gotoStmt(base, s)
	case *ast.Select:
		return a.selectStmt(base, s)
	case *ast.Put:
		a.stackOK = true
		defer func() { a.stackOK = false }()

		return a.stream(base, s.Options, false)
	case *ast.Return:
		return a.returnStmt(base, s)
	case *ast.Stop:
		return &Stop{StmtBase: base}
	case *ast.Null:
		return &Null{StmtBase: base}
	case *ast.Entry:
		if where := a.entryBarred(); where != "" {
			a.report("ENTRYPLACE", s.KeywordPos, where)

			return nil
		}

		if ep := a.entryStmts[s]; ep != nil {
			base.Label = "" // the entry constant's, not a statement's label

			return &EntryStmt{StmtBase: base, Entry: ep}
		}
	case *ast.Open:
		return a.open(base, s)
	case *ast.Close:
		return a.closeStmt(base, s)
	case *ast.Get:
		a.stackOK = true
		defer func() { a.stackOK = false }()

		return a.stream(base, s.Options, true)
	case *ast.RecordIO:
		return a.record(base, s)
	case *ast.On:
		return a.onStatement(base, s)
	case *ast.Revert:
		return a.revertStatement(base, s)
	case *ast.Signal:
		return a.signalStatement(base, s)
	case *ast.Format:
		a.formatStatement(s, src.Label, src.Pos)
	case *ast.BlockStmt:
		if b := a.nested(s); b != nil {
			return &Begin{StmtBase: base, Block: b}
		}
	case *ast.Call:
		a.stackOK = true
		defer func() { a.stackOK = false }()

		return a.callStmt(base, s)
	case *ast.Allocate:
		return a.allocateList(base, s)
	case *ast.Free:
		return a.freeList(base, s)
	default:
		a.notImpl(src.Pos, "the "+statementName(s)+" statement")
	case *ast.Bad:
		// Reported by the parser; a group it began is still worth a look.
		a.statements(s.Body)
	}

	return nil
}

// action analyzes an IF's THEN or ELSE action. One that was reported
// becomes a null statement, so the IF keeps its shape.
func (a *analyzer) action(s ast.Stmt) Stmt {
	if t := a.statement(s); t != nil {
		return t
	}

	return &Null{StmtBase: StmtBase{Pos: s.Base().Pos}}
}

// assign analyzes an assignment: each target a variable, an element, or a
// whole array or structure, and the value one that converts to each
// target's type in the subset (A.3.4). A whole array's value is every
// element's (10.1.4), a structure's every base member's; an aggregate as
// the value goes only to one like it (10.1.4, 10.2.3).
func (a *analyzer) assign(base StmtBase, s *ast.Assign) Stmt {
	return a.assignOrArray(base, s.Targets, s.Value)
}

// assignOrArray analyzes an assignment, or, when its value is an array
// expression or its one target a cross section, an array assignment
// (arrayexpr.go). A value that is just a whole array is the 1983 manual's
// array assignment, assignTo's.
func (a *analyzer) assignOrArray(base StmtBase, targets []ast.Expr, value ast.Expr) Stmt {
	if len(targets) == 1 && a.arrayCtx == nil {
		bare := false

		switch value.(type) {
		case *ast.Name, *ast.Qualified:
			bare = true
		}

		if (!bare && a.arrayOperands(value)) || a.hasStar(targets[0]) {
			return a.arrayAssign(base, targets[0], value)
		}
	}

	return a.assignTo(base, targets, value)
}

// hasStar reports whether a reference has * among its subscripts: a cross
// section.
func (a *analyzer) hasStar(e ast.Expr) bool {
	parts, ok := flatten(e)
	if !ok {
		return false
	}

	for _, p := range parts {
		for _, arg := range p.args {
			if _, star := arg.(*ast.Star); star {
				return true
			}
		}
	}

	return false
}

// compoundAssign analyzes IBM's compound assignment, X op= e, a govax
// extension: X = X op (e), the operator applied to the target and the
// value, and the result assigned. IBM evaluates the target's subscripts
// and locator once; they are evaluated twice here, which only a function
// reference in them could tell, so that is NOTIMPL. One target only
// (govax's choice).
func (a *analyzer) compoundAssign(base StmtBase, s *ast.Assign) Stmt {
	if len(s.Targets) != 1 {
		a.report("COMPOUNDTARGETS", s.OpPos, s.Op.String()+"=")

		return nil
	}

	value := &ast.Infix{Op: s.Op, OpPos: s.OpPos, Left: s.Targets[0], Right: s.Value}

	stmt := a.assignOrArray(base, s.Targets, value)
	if as, ok := stmt.(*Assign); ok && targetCalls(as.Targets[0]) {
		a.notImpl(s.OpPos, "a compound assignment whose target calls a function")

		return nil
	}

	return stmt
}

// targetCalls reports whether a target's subscripts, locator, or
// pseudovariable's arguments have a function reference in them.
func targetCalls(target Expr) bool {
	switch t := target.(type) {
	case *Ref:
		return t.Locator != nil && hasCall(t.Locator)
	case *Elem:
		return hasCall(t) || t.Locator != nil && hasCall(t.Locator)
	}

	return hasCall(target)
}

// assignTo analyzes an assignment of the value to the targets.
func (a *analyzer) assignTo(base StmtBase, targets []ast.Expr, valueExpr ast.Expr) Stmt {
	value := a.aggregateDynamicOK(valueExpr)
	stmt := &Assign{StmtBase: base, Value: value}
	ok := value.Type().Kind != Invalid
	whole := false

	for _, t := range targets {
		target := a.target(t)
		if target == nil {
			ok = false

			continue
		}

		stmt.Targets = append(stmt.Targets, target)

		switch {
		case !ok:
		case isAggregate(value) && (runTimeAggregate(value) || runTimeAggregate(target)):
			ok = a.runTimeAssign(target, value)
		case isAggregate(value):
			ok = a.aggregateAssign(target, value)
		case target.Type().Kind == Structure:
			whole = true
			ok = a.fill(target, value, t.Position())
		case isWhole(target) && unconnected(target):
			a.report("UNCONNECTED", target.Position(), refName(target))

			ok = false
		default:
			if target.Type().Kind == OffsetValue {
				a.areaHint = a.areaOf(target)
			}

			converted, fits := a.convertTo(value, target.Type(), t.Position(), "ASSIGNCVT")
			a.areaHint = nil
			if fits && len(targets) == 1 {
				stmt.Value = converted
			}

			ok = fits
		}
	}

	// With several targets, or a structure given a scalar, the value stays
	// as it is, and is converted to each target's type as it is stored. A
	// decimal constant is made binary once if every target is FIXED BINARY.
	if ok && (len(targets) > 1 || whole) && allBinary(stmt.Targets) {
		stmt.Value = a.toBinary(value)
	}

	if !ok {
		return nil
	}

	return stmt
}

// allBinary reports whether every scalar an assignment stores into is
// FIXED BINARY: each target, or each base member of a structure target.
func allBinary(targets []Expr) bool {
	binary := true

	for _, t := range targets {
		if t.Type().Kind != Structure {
			binary = binary && t.Type().Kind == FixedBinary

			continue
		}

		eachBase(nodeOf(t), func(m *Symbol) {
			binary = binary && m.Type.Kind == FixedBinary
		})
	}

	return binary
}

// aggregateAssign checks an aggregate value given to a target: a whole
// array to an array of its type and bounds (10.1.4), a structure to one
// identical to it (10.2.3), neither an unconnected array (10.2.4.2).
func (a *analyzer) aggregateAssign(target, value Expr) bool {
	for _, e := range []Expr{value, target} {
		if unconnected(e) {
			a.report("UNCONNECTED", e.Position(), refName(e))

			return false
		}
	}

	sized := sizedWhole(target) || sizedWhole(value)

	switch {
	case aggregateBroken(value) || aggregateBroken(target):
		return false
	case sized && (sizedArea(nodeOf(target)) || sizedArea(nodeOf(value))):
		a.notImpl(value.Position(), "assigning a structure with an AREA member whose extent isn't a constant")

		return false
	case sized:
		// Both are whole structures, neither an array (a sized one never
		// is, and copySized walks two by their members).
		t, okT := target.(*Ref)
		v, okV := value.(*Ref)

		if okT && okV && t.Sym.IsStructure() && v.Sym.IsStructure() && t.Sym.Array == nil && v.Sym.Array == nil &&
			sizedMatch(t.Sym, v.Sym) {
			return true
		}

		a.report("STRUCTASSIGN", value.Position(), refName(value))

		return false
	case sameAggregate(target, value):
		return true
	case value.Type().Kind == Structure:
		a.report("STRUCTASSIGN", value.Position(), refName(value))
	default:
		a.report("ARRAYASSIGN", value.Position(), refName(value))
	}

	return false
}

// runTimeAssign checks an array assigned to a whole array when either's
// bounds are known only when the program runs (sameRunTimeArray): neither
// an unconnected array (10.2.4.2), nor an array of structures with a
// member the subset can't compile.
func (a *analyzer) runTimeAssign(target, value Expr) bool {
	for _, e := range []Expr{value, target} {
		if unconnected(e) {
			a.report("UNCONNECTED", e.Position(), refName(e))

			return false
		}
	}

	if aggregateBroken(value) || aggregateBroken(target) {
		return false
	}

	if !sameRunTimeArray(target, value) {
		if value.Type().Kind == Structure {
			a.report("STRUCTASSIGN", value.Position(), refName(value))

			return false
		}

		a.report("ARRAYASSIGN", value.Position(), refName(value))

		return false
	}

	return true
}

// fill checks a scalar value given to a structure: every base member is
// given it converted to its own type (A.9). (A whole array given a scalar
// is converted to its elements' type, as a scalar target is.) An array of
// structures that is a member of another is unconnected, and can't be
// assigned (10.2.4.2).
func (a *analyzer) fill(target, value Expr, pos source.Pos) bool {
	if unconnected(target) {
		a.report("UNCONNECTED", target.Position(), refName(target))

		return false
	}

	if aggregateBroken(target) {
		return false
	}

	// One ASSIGNCVT for the statement, at the first member the value
	// crosses to.
	ok, warn := true, "ASSIGNCVT"

	eachBase(nodeOf(target), func(m *Symbol) {
		if ok {
			_, ok = a.convertTo(value, m.Type, pos, warn)
			if crosses(value.Type(), m.Type) {
				warn = ""
			}
		}
	})

	return ok
}

// target is an assignment's target: a Ref to a variable (perhaps a whole
// array or structure) or an Elem; nil if it is neither (reported).
func (a *analyzer) target(e ast.Expr) Expr {
	// The first name resolved is the target's, which the cross reference
	// marks assigned (resolve clears the flag, so a subscript's names
	// aren't).
	a.assigning = true

	defer func() { a.assigning = false }()

	switch e := e.(type) {
	case *ast.Name:
		sym := a.lookup(e)

		switch {
		case sym == nil:
			return nil
		case sym.broken:
			return nil
		case sym.Class != Variable:
			a.report("NOTVARIABLE", e.Pos, e.Name, sym.describe())

			return nil
		}

		ref, ok := a.locate(&Ref{Sym: sym, Pos: e.Pos}, nil).(*Ref)
		if !ok || !a.writable(sym, ref) {
			return nil
		}

		if referWhole(ref) {
			a.notImpl(ref.Pos, "a structure with REFER in it used whole (its members are)")

			return nil
		}

		return ref
	case *ast.Apply, *ast.Qualified, *ast.Locate:
		switch r := a.ref(e).(type) {
		case *Elem:
			if a.writable(r.Sym, r) {
				return r
			}
		case *Ref:
			if referWhole(r) {
				a.notImpl(r.Pos, "a structure with REFER in it used whole (its members are)")

				return nil
			}

			if a.writable(r.Sym, r) {
				return r
			}
		case *Substr:
			return a.substrTarget(r)
		case *Unspec:
			return a.overlayTarget(r, r.Of)
		case *BuiltinCall:
			if r.Fn == FnInt || r.Fn == FnPosint {
				return a.intTarget(r)
			}

			if r.Fn == FnPageno || r.Fn == FnOnsource || r.Fn == FnOnchar {
				// PAGENO(f) = n sets the page's number (12.5); IBM's
				// ONSOURCE() = s and ONCHAR() = c fix a CONVERSION's text.
				return r
			}

			a.report("NOTVARIABLE", e.Position(), "this", "an expression")

			return nil
		case *StringOf:
			return a.overlayTarget(r, r.Of)
		case *Part:
			// IBM's REAL and IMAG pseudovariables of a complex
			// reference (a govax extension, complexfns.go).
			if t := partTarget(r.Of); t != nil && a.writable(t.sym, t.expr) {
				return r
			}

			a.report("NOTVARIABLE", e.Position(), "this", "an expression")
		case *broken:
		default:
			a.report("NOTVARIABLE", e.Position(), "this", "an expression")
		}

		return nil
	}

	a.expr(e) // reports the form

	return nil
}

// convertTo checks that value can be assigned to a target of type to in
// the subset, and returns it converted where the compiler converts: an
// integer constant made binary (and checked to fit the target's storage,
// A.1.1), any other arithmetic constant converted to the target's type
// (convertConst), a character constant padded or cut to the target's
// length, a bit constant padded with zeros or cut. A value the program
// computes of another arithmetic kind is converted to the target's type
// when it runs (Convert, A.5); one of the same kind is moved to the
// target's scale or format by the store itself. Between arithmetic,
// character, and bit values the conversion is convert.go's (toText,
// fromText, toBits, fromBits, bitsToText).
// warn is the message for a conversion between arithmetic, character, and
// bit values (ASSIGNCVT or INITCVT), "" for none.
func (a *analyzer) convertTo(value Expr, to Type, pos source.Pos, warn string) (Expr, bool) {
	from := value.Type()
	c, isConst := value.(*Const)

	if from.Kind == Invalid || to.Kind == Invalid {
		return value, false
	}

	if from.IsComplex() || to.IsComplex() {
		return a.convertComplex(value, to, pos, warn)
	}

	if warn != "" && crosses(from, to) && computational(from) && computational(to) {
		a.report(warn, value.Position(), from.String(), to.String())
	}

	switch {
	case from.Kind == AreaValue && to.Kind == AreaValue && (from.Length != to.Length || from.Star || to.Star),
		(from.Kind == AreaValue) != (to.Kind == AreaValue):
		a.report("AREAASSIGN", value.Position(), from.String(), to.String())

		return value, false
	case from.Noncomputational() && from.Kind == to.Kind:
		return value, true
	case from.IsLocator() && to.IsLocator():
		// POINTER and OFFSET convert by an area: an offset variable's
		// own, or the target's (areaHint).
		area := a.areaHint
		if to.Kind == PointerValue {
			area = a.areaOf(value)
		}

		return a.relocate(value, to, area, value.Position())
	case from.Noncomputational() || to.Noncomputational():
		a.report(pairUse(from, to), value.Position())

		return value, false
	case to.Kind == Picture:
		return a.toPicture(value, to, pos)
	case from.Kind == Picture && to.Kind == Character:
		return convertString(picText(value), to), true
	case from.Kind == Picture:
		return a.convertTo(a.picValue(value), to, pos, "")
	case from.IsArithmetic() && to.IsArithmetic() && !isConst:
		if from.Kind == to.Kind || from.IsFloat() && to.IsFloat() {
			return value, true
		}

		return &Convert{Operand: value, T: to}, true
	case from.IsArithmetic() && to.IsFloat():
		converted := a.toFloat(value, to)

		return converted, converted.Type().Kind != Invalid
	case from.IsArithmetic() && to.IsArithmetic():
		if to.Kind == FixedDecimal || to.Scale != 0 || c.T.Kind != FixedDecimal || c.T.Scale != 0 {
			return a.convertConst(c, to)
		}

		if !fitsStorage(c.Value, to) {
			a.report("CONSTRANGE", c.Pos, c.Value.String(), to.String())

			return value, false
		}

		return a.toBinary(c), true
	case from.IsString() && from.Kind == to.Kind:
		return convertString(value, to), true
	case from.IsArithmetic() && to.Kind == Character:
		return a.toText(value, to), true
	case from.Kind == Character && to.IsArithmetic():
		return a.fromText(value, to)
	case (from.IsArithmetic() || from.Kind == Character) && to.Kind == Bit:
		return a.toBits(value, to)
	case from.Kind == Bit && to.IsArithmetic():
		return a.fromBits(value, to)
	case from.Kind == Bit && to.Kind == Character:
		return bitsToText(value, to), true
	}

	if from.Noncomputational() || to.Noncomputational() {
		a.report("NOCONVERT", pos, from.String(), to.String())
	} else {
		a.notImpl(pos, "converting "+from.String()+" to "+to.String())
	}

	return value, false
}

// fitsStorage reports whether v fits in the storage of a FIXED BINARY type:
// a byte, word, or longword, whatever its precision (A.1.1's rule for
// binary targets).
func fitsStorage(v *big.Int, t Type) bool {
	bits := uint(8 * t.Size())
	limit := new(big.Int).Lsh(big.NewInt(1), bits-1)

	return v.Cmp(limit) < 0 && v.Cmp(new(big.Int).Neg(limit)) >= 0
}

// test analyzes an IF's, a WHEN's, or a DO's WHILE or UNTIL test: a bit
// string, true "if any bit of the value is 1" (14.4), whatever its length.
// A value of another type is converted to one (NOTBIT). stacked reports
// that the test makes a string on the stack, whose room the IR gives back
// before it branches (ir's branchStacked).
func (a *analyzer) test(e ast.Expr, of string) (test Expr, stacked bool) {
	outer, before := a.stackOK, a.stackUsed
	a.stackOK = true

	defer func() { a.stackOK = outer }()

	test = a.bitOperand(a.expr(e), "for "+of+"'s test")

	return test, a.stackUsed > before
}

// do analyzes a DO group: its kind's parts, then its statements. The
// group is on the stack of DO groups a LEAVE in it may leave (dos) while
// its statements are analyzed.
func (a *analyzer) do(base StmtBase, s *ast.Do) Stmt {
	stmt := &Do{StmtBase: base}

	if s.End != nil {
		stmt.EndPos = s.End.Pos
	}

	ok := true

	switch s.Kind {
	case ast.DoGroup:
		stmt.Kind = DoGroup
	case ast.DoWhile:
		stmt.Kind = DoWhile

		if s.While != nil {
			stmt.While, stmt.WhileStacked = a.test(s.While, "DO WHILE")
			ok = ok && stmt.While.Type().Kind != Invalid
		}

		if s.Until != nil {
			stmt.Until, stmt.UntilStacked = a.test(s.Until, "DO UNTIL")
			ok = ok && stmt.Until.Type().Kind != Invalid
		}
	case ast.DoControlled:
		stmt.Kind = DoControlled
		ok = a.controlled(stmt, s)
	}

	if stmt.Kind != DoGroup {
		a.loops++
	}

	a.dos = append(a.dos, stmt)
	stmt.Body = a.statements(s.Body)
	a.dos = a.dos[:len(a.dos)-1]

	if stmt.Kind != DoGroup {
		a.loops--
	}

	if !ok {
		return nil
	}

	return stmt
}

// leave analyzes LEAVE [label] (14.7): the innermost DO group around it,
// or the one its label names, which must be a label constant (a
// subscripted one with a constant subscript) on a DO around it in its
// block (BADLEAVE otherwise).
//
// ITERATE [label], IBM's, goes to the END of the innermost iterative DO
// group around it, or of the one its label names, and so on to its next
// pass (BADITERATE otherwise): a govax extension.
func (a *analyzer) leave(base StmtBase, s *ast.Leave) Stmt {
	bad := "BADLEAVE"
	if s.Iterate {
		bad = "BADITERATE"
	}

	if s.Target == nil {
		for i := len(a.dos) - 1; i >= 0; i-- {
			if !s.Iterate || a.dos[i].Kind != DoGroup {
				return &Leave{StmtBase: base, Target: a.dos[i], Iterate: s.Iterate}
			}
		}

		inside := "a DO group"
		if s.Iterate {
			inside = "an iterative DO group"
		}

		a.report(bad, base.Pos, "isn't inside "+inside+" in its block")

		return nil
	}

	name := ""

	switch t := s.Target.(type) {
	case *ast.Name:
		name = t.Name
	case *ast.Apply:
		if n, ok := t.Fn.(*ast.Name); ok && len(t.Args) == 1 {
			if v := a.integer(a.expr(t.Args[0])); v != nil {
				if k, isConst := intConst(v); isConst {
					name = fmt.Sprintf("%s(%d)", n.Name, k)
				}
			}
		}
	}

	for i := len(a.dos) - 1; i >= 0 && name != ""; i-- {
		if strings.EqualFold(a.dos[i].Label, name) {
			return &Leave{StmtBase: base, Target: a.dos[i], Iterate: s.Iterate}
		}
	}

	a.report(bad, s.Target.Position(), "names no DO group around it in its block")

	return nil
}

// controlled analyzes a controlled DO's variable and its specifications
// (14.1.4, 14.1.5). The variable may be of any arithmetic type, or of any
// scalar type with REPEAT; each start is assigned to it, converted (A.5).
//
// A FIXED BINARY(p) variable whose one specification has an integer start,
// limit, and step, and no WHILE, UNTIL, or REPEAT, has the IR's longword
// loop (each part made FIXED BINARY). Any other is done as IBM's expansion
// of the DO says, in PL/I's own types: the limit and the step are held in
// temporaries of their own types (Held), the test compares the variable
// with the limit in their derived type, and the variable is given its
// value plus the step, computed in their derived type and converted back
// (DoSpec.Test and DoSpec.Next).
func (a *analyzer) controlled(stmt *Do, s *ast.Do) bool {
	ok := true
	repeat := false

	for _, spec := range s.Specs {
		repeat = repeat || spec.Repeat != nil
	}

	var v Expr

	switch r := a.target(s.Var).(type) {
	case nil:
		ok = false
	case *Elem, *Ref:
		t := r.Type()

		switch {
		case t.Kind == Structure:
			a.report("STRUCTSCALAR", r.Position(), refName(r))

			ok = false
		case isAggregate(r):
			a.report("ARRAYSCALAR", r.Position(), refName(r))

			ok = false
		case t.IsComplex():
			a.report("COMPLEXUSE", r.Position(), "as a DO's control variable")

			ok = false
		case !t.IsArithmetic() && !(repeat && (computational(t) || t.IsLocator())):
			// A REPEAT DO steps through any value it can assign: a
			// string, or a pointer or offset down a list (UG 18.2).
			a.notImpl(r.Position(), "a "+t.String()+" control variable")

			ok = false
		default:
			v = r
		}
	default:
		ok = false
	}

	if !ok {
		return false
	}

	stmt.Var = v

	for _, spec := range s.Specs {
		ds, good := a.doSpec(stmt, len(s.Specs) == 1, spec)
		if !good {
			ok = false

			continue
		}

		stmt.Specs = append(stmt.Specs, ds)
	}

	return ok
}

// doSpec analyzes one specification of a controlled DO; alone reports
// whether it is the DO's only one (which the longword loop needs).
func (a *analyzer) doSpec(stmt *Do, alone bool, spec *ast.DoSpec) (*DoSpec, bool) {
	ok := true
	ds := &DoSpec{ByBeforeTo: spec.ByBeforeTo, Repeat: spec.Repeat != nil}
	vt := stmt.Var.Type()

	// part analyzes a start, limit, or step: an arithmetic value (a REPEAT
	// DO's start may be any value assignable to its variable).
	part := func(e ast.Expr, what string, anyType bool) Expr {
		if e == nil {
			return nil
		}

		value := a.expr(e)

		switch t := value.Type(); {
		case t.Kind == Invalid:
			ok = false
		case !t.IsArithmetic() && !(anyType && (computational(t) || t.IsLocator())):
			a.notImpl(e.Position(), "a "+t.String()+" "+what+" in a DO")

			ok = false
		}

		return value
	}

	start := part(spec.Start, "start", ds.Repeat)
	limit, step := part(spec.To, "limit", false), part(spec.By, "step", false)
	thru := part(spec.Thru, "limit", false)

	var next Expr
	if ds.Repeat {
		next = part(spec.Repeat, "REPEAT value", true)
	}

	if spec.While != nil {
		ds.While, ds.WhileStacked = a.test(spec.While, "WHILE")
		ok = ok && ds.While.Type().Kind != Invalid
	}

	if spec.Until != nil {
		ds.Until, ds.UntilStacked = a.test(spec.Until, "UNTIL")
		ok = ok && ds.Until.Type().Kind != Invalid
	}

	if !ok {
		return nil, false
	}

	if spec.Thru != nil {
		return ds, a.thruDo(ds, stmt.Var, start, thru, spec.Down)
	}

	_, isRef := stmt.Var.(*Ref)
	simple := alone && isRef && !ds.Repeat && ds.While == nil && ds.Until == nil &&
		vt.Kind == FixedBinary && vt.Scale == 0

	for _, x := range []Expr{start, limit, step} {
		simple = simple && (x == nil || x.Type().IsInteger())
	}

	if simple {
		binary := func(e Expr) Expr {
			if e == nil {
				return nil
			}

			return a.toBinary(e)
		}

		ds.Start, ds.To, ds.By = binary(start), binary(limit), binary(step)

		for _, x := range []Expr{ds.Start, ds.To, ds.By} {
			ok = ok && (x == nil || x.Type().Kind != Invalid)
		}

		return ds, ok
	}

	if ds.Repeat {
		converted, good := a.convertTo(start, vt, start.Position(), "ASSIGNCVT")
		if !good {
			return nil, false
		}

		ds.Start = converted

		ds.Next, good = a.convertTo(next, vt, next.Position(), "ASSIGNCVT")

		return ds, good
	}

	return ds, a.generalDo(ds, stmt.Var, start, limit, step)
}

// generalDo fills in a specification that isn't the longword loop: its
// start converted to the variable's type, its limit and step kept, and
// Test and Next built from the variable and the held values (Held; a
// constant needs no holding). The test is the variable at most the limit
// for a step of 0 or more, at least the limit for a negative one (a
// constant step's sign known now); with no limit there is none. With
// neither limit nor step, Next is nil: the specification runs once.
func (a *analyzer) generalDo(ds *DoSpec, v Expr, start, limit, step Expr) bool {
	t := v.Type()

	converted, ok := a.convertTo(start, t, start.Position(), "ASSIGNCVT")
	if !ok {
		return false
	}

	ds.Start = converted
	ds.To, ds.By = limit, step

	if limit == nil && step == nil {
		return true
	}

	// held is a limit or step as the loop reads it.
	held := func(e Expr, part HeldPart) Expr {
		if _, isConst := e.(*Const); isConst {
			return e
		}

		return &Held{Part: part, T: e.Type(), Pos: e.Position()}
	}

	pos := v.Position()

	by := Expr(&Const{T: Decimal(1), Value: big.NewInt(1), Pos: pos})
	if step != nil {
		by = held(step, HeldStep)
	}

	sum := a.arithmetic(pos, Add, v, by)
	if sum.Type().Kind == Invalid {
		return false
	}

	ds.Next, ok = a.convertTo(sum, t, pos, "")
	if !ok || limit == nil {
		return ok
	}

	to := held(limit, HeldLimit)
	upward := a.compare(pos, Le, v, to)
	downward := a.compare(pos, Ge, v, to)

	if upward.Type().Kind == Invalid || downward.Type().Kind == Invalid {
		return false
	}

	switch c, isConst := by.(*Const); {
	case isConst && c.Rat().Sign() >= 0:
		ds.Test = upward
	case isConst:
		ds.Test = downward
	default:
		zero := &Const{T: Decimal(1), Value: big.NewInt(0), Pos: pos}
		ds.Test = &Logical{
			Op:    Or,
			Left:  &Logical{Op: And, Left: a.compare(pos, Ge, by, zero), Right: upward, T: bit1},
			Right: &Logical{Op: And, Left: a.compare(pos, Lt, by, zero), Right: downward, T: bit1},
			T:     bit1,
		}
	}

	return true
}

// thruDo fills in IBM's UPTHRU or (down) DOWNTHRU specification (a govax
// extension; DoSpec.Thru): its start converted to the variable's type,
// its limit held as TO's is, the variable compared with it after each
// pass, and stepped by 1 (or -1) only when it hasn't reached it, so it
// never steps past (IBM's expansion of the DO).
func (a *analyzer) thruDo(ds *DoSpec, v Expr, start, limit Expr, down bool) bool {
	t := v.Type()

	converted, ok := a.convertTo(start, t, start.Position(), "ASSIGNCVT")
	if !ok {
		return false
	}

	ds.Start, ds.To = converted, limit

	pos := v.Position()
	one := &Const{T: Decimal(1), Value: big.NewInt(1), Pos: pos}

	op, reached := Add, Ge
	if down {
		op, reached = Sub, Le
	}

	sum := a.arithmetic(pos, op, v, one)
	if sum.Type().Kind == Invalid {
		return false
	}

	if ds.Next, ok = a.convertTo(sum, t, pos, ""); !ok {
		return false
	}

	held := limit
	if _, isConst := limit.(*Const); !isConst {
		held = &Held{Part: HeldLimit, T: limit.Type(), Pos: limit.Position()}
	}

	ds.Thru = a.compare(pos, reached, v, held)

	return ds.Thru.Type().Kind != Invalid
}

// listItem analyzes one item of a LIST: a FIXED or CHARACTER expression,
// a whole array of them, written an element at a time in row-major order
// (10.1.5), or a structure, written a base member at a time in the order
// declared, each element of an array of structures in turn (17.1.2.1). A decimal constant stays decimal: it is written as FIXED
// DECIMAL, in fewer columns than its binary conversion would take (A.5.2).
func (a *analyzer) listItem(e ast.Expr) Expr {
	value := a.aggregateDynamicOK(e)

	switch t := value.Type(); t.Kind {
	case Invalid:
		return nil
	case Structure:
		if aggregateBroken(value) {
			return nil
		}
	}

	return value
}
