package sema

import (
	"fmt"
	"slices"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
)

// Entry points and entry data (13.1.3, 13.2.1; Phase 125's A.9).
//
// A procedure is entered at its PROCEDURE statement or at any of its
// ENTRY statements, each with parameters and RETURNS of its own: each is a
// Signature. A declared entry (DECLARE X ENTRY(...) RETURNS(...)) has one
// too, made from its descriptors: what calls of an external procedure, an
// ENTRY variable, or an ENTRY parameter are checked against, since the
// procedure itself isn't in sight. A call's Callee says what it invokes:
//
//	an internal procedure   Proc (and Entry, for an ENTRY statement's
//	                        point), called with its static link
//	an external procedure   Global, its global name, with no link
//	an entry value          Value, an ENTRY variable's (or parameter's,
//	                        or element's) two longwords: the routine's
//	                        address and the static link it needs
//
// An entry constant used as a value is an EntryConst, the routine and the
// link of this activation, two longwords like a LABEL value; = and ^= are
// its only comparisons.

// Signature is an entry point's parameters, in order, and its RETURNS.
type Signature struct {
	Params []*Symbol

	// Returns is a function's RETURNS type, nil for a subroutine (or a
	// function whose descriptor was wrong); ResultBy is how its value
	// comes back, and Result the value's place inside the procedure, the
	// symbol $RESULT: a frame variable for a value in R0:R1, else a
	// parameter, the hidden first argument (functions.go).
	Returns  *Type
	ResultBy ResultMechanism
	Result   *Symbol

	// Written says RETURNS was written, good or not: a function.
	Written bool

	// Variable is OPTIONS(VARIABLE), a declared entry's (13.2.1.1): a call
	// may give fewer arguments than there are descriptors, or more, the
	// last descriptor serving for each extra one.
	Variable bool

	// returns is the RETURNS descriptor, and returnsPos where it stands,
	// until returnsOf types it.
	returns    []*ast.Attr
	returnsPos source.Pos
}

// EntryPoint is an ENTRY statement's entry point (13.1.3): its label,
// where it stands, its procedure, and its own parameters and RETURNS.
type EntryPoint struct {
	Name string
	Pos  source.Pos
	Proc *Block
	Signature
}

// Callee is what a CALL statement or a function reference invokes, and
// Sig what its arguments are matched to.
type Callee struct {
	Proc   *Block
	Entry  *EntryPoint
	Global string
	Value  Expr
	Sig    *Signature
}

// Name is the callee's name, for a dump: the procedure's, the entry
// point's, the external one's, or the entry value's expression.
func (c *Callee) Name() string {
	switch {
	case c.Entry != nil:
		return c.Entry.Name
	case c.Proc != nil:
		return c.Proc.Name
	case c.Global != "":
		return c.Global
	case c.Value != nil:
		return Expression(c.Value)
	}

	return "?"
}

// entryType is an ENTRY value's type.
var entryType = Type{Kind: EntryValue}

// entryPoints makes a procedure's ENTRY statements' entry points (13.1.3),
// each with its own parameters (declared in the procedure, as its
// PROCEDURE statement's are) and RETURNS. The statements are found where
// the procedure's own statements are, not in its nested blocks.
func (a *analyzer) entryPoints(src *ast.Block, block *Block) {
	walkStatements(src.Body, func(s ast.Stmt) {
		e, ok := s.(*ast.Entry)
		if !ok || e.Label == "" {
			return
		}

		ep := &EntryPoint{Name: e.Label, Pos: e.KeywordPos, Proc: block}
		ep.Params = a.parameters(e.Params)

		if len(e.Returns) > 0 {
			ep.returns, ep.returnsPos = e.Returns, e.Returns[0].Pos
		}

		block.Entries = append(block.Entries, ep)
		a.entryStmts[e] = ep
	})
}

// entryReturns types each ENTRY statement's RETURNS. Every entry point of
// a procedure returns what its PROCEDURE statement does, so that one RETURN
// statement suits them all, and shares the procedure's $RESULT; or, in a
// function whose value comes back in R0:R1, an entry point may be a
// subroutine, with no RETURNS (Block.Mixed), as the User's Guide's Sample
// Program 18-1's are: there RETURN may have a value or not, and the END
// returns. An entry point returning another type (converted by RETURN as
// the entry used), or a function entry point of a subroutine, is NOTIMPL.
func (a *analyzer) entryReturns(b *Block) {
	for _, ep := range b.Entries {
		a.returnsOf(&ep.Signature, b)

		switch {
		case ep.Written != b.Written:
			if b.Written && !ep.Written && b.ResultBy == ResultInRegisters {
				b.Mixed = true

				continue
			}

			a.notImpl(ep.Pos, "an ENTRY statement whose RETURNS isn't its procedure's")
		case b.Returns != nil && ep.Returns != nil && (*b.Returns != *ep.Returns || b.ResultBy != ep.ResultBy):
			a.notImpl(ep.Pos, "an ENTRY statement whose RETURNS isn't its procedure's")
		}

		ep.Result = b.Result
	}
}

// calleeOf is what a CALL or function reference of sym, written as name,
// invokes: an internal procedure (or its ENTRY statement's point), an
// external one by its global name, or an entry value. A procedure of the
// compilation is checked against its own parameters; anything else
// against its declaration's descriptors.
func (a *analyzer) calleeOf(sym *Symbol, name *ast.Name) (Callee, bool) {
	sig := sym.Sig
	if sig == nil {
		sig = &Signature{}
	}

	switch {
	case sym.Class == Variable && sym.Type.Kind == EntryValue:
		return Callee{Value: &Ref{Sym: sym, Pos: name.Pos}, Sig: sig}, true
	case sym.Class != Entry:
		a.report("NOTENTRY", name.Pos, name.Name, sym.describe())

		return Callee{}, false
	case sym.Proc == nil:
		if establishers[sym.Name] {
			a.establishes = append(a.establishes, establishCall{block: a.block, pos: name.Pos, name: sym.Name})
		}

		return Callee{Global: sym.Name, Sig: sig}, true
	}

	sig = &sym.Proc.Signature
	if sym.Entry != nil {
		sig = &sym.Entry.Signature
	}

	if sym.Proc.Parent.Kind == FileBlock {
		return Callee{Global: sym.Name, Sig: sig}, true
	}

	return Callee{Proc: sym.Proc, Entry: sym.Entry, Sig: sig}, true
}

// isEntryArray reports whether sym is an array of ENTRY variables, whose
// first parenthesized list is its subscripts and a second the arguments of
// the element's invocation: CALL E(I), CALL E(I)(X), and F(I)() in an
// expression (13.1.4's "entry variable").
func isEntryArray(sym *Symbol) bool {
	return sym != nil && !sym.broken && sym.Class == Variable && sym.Member == nil &&
		sym.Attributes != nil && sym.Attributes.Dims != nil && sym.Type.Kind == EntryValue
}

// entryElement is what an element of an array of entry variables,
// written as element (the array's name and its subscripts), invokes: the
// element's value, matched to the array's declared descriptors.
func (a *analyzer) entryElement(sym *Symbol, element *ast.Apply) (Callee, bool) {
	value := a.expr(element)
	if value.Type().Kind != EntryValue {
		return Callee{}, false
	}

	sig := sym.Sig
	if sig == nil {
		sig = &Signature{}
	}

	return Callee{Value: value, Sig: sig}, true
}

// EntryConst is an entry constant used as a value (13.2.1.2): Callee
// names the routine, and, for an internal procedure, the activation whose
// frame its static link is, the one this reference is made in or the one
// around it the procedure is declared in.
type EntryConst struct {
	Callee
	Pos source.Pos
}

func (e *EntryConst) Type() Type           { return entryType }
func (e *EntryConst) Position() source.Pos { return e.Pos }

// entryConst is an entry constant's value.
func (a *analyzer) entryConst(sym *Symbol, name *ast.Name) Expr {
	callee, ok := a.calleeOf(sym, name)
	if !ok {
		return &broken{pos: name.Pos}
	}

	return &EntryConst{Callee: callee, Pos: name.Pos}
}

// declaredSig is a declared entry's signature: its parameter descriptors
// each a parameter of its own, with how it is passed (VALUE, ANY), and its
// RETURNS and OPTIONS(VARIABLE) (13.2.1, 13.2.2). A structure's
// descriptors, a level-1 descriptor and its members', are one parameter
// (structureParameter).
func (a *analyzer) declaredSig(sym *Symbol, set *Attributes) *Signature {
	sig := &Signature{}

	for _, o := range set.Options {
		if o.Name == "VARIABLE" && !o.Parens {
			sig.Variable = true
		} else {
			a.notImpl(o.Pos, "OPTIONS("+o.Name+") of an entry")
		}
	}

	if sig.Variable && len(set.Params) == 0 {
		a.report("OPTVARIABLE", sym.Pos, sym.Name)
	}

	for i := 0; i < len(set.Params); i++ {
		p := set.Params[i]
		name := fmt.Sprintf("parameter %d of %s", len(sig.Params)+1, sym.Name)

		// A structure's descriptor is a level-1 descriptor followed by its
		// members', each with a level number (13.1.8.1's SEND_REC); a
		// level-1 descriptor with none after it describes a scalar.
		if p.Level > 0 {
			n := structureDescriptors(set.Params[i:])

			if p.Level > 1 {
				a.report("DESCLEVEL", p.Pos, len(sig.Params)+1, sym.Name, p.Level)

				ps := &Symbol{Name: name, Class: Variable, Pos: p.Pos, Parameter: true, Block: sym.Block,
					Declared: p, Type: invalid, broken: true}
				sig.Params = append(sig.Params, ps)
				i += n - 1

				continue
			}

			if n > 1 {
				sig.Params = append(sig.Params, a.structureParameter(name, sym.Block, set.Params[i:i+n]))
				i += n - 1

				continue
			}
		}

		ps := &Symbol{Name: name, Class: Variable, Pos: p.Pos,
			Parameter: true, Block: sym.Block, Declared: p}

		switch {
		case p.Broken:
			ps.broken = true
		case p.Data == AnyData && p.Value:
			ps.Pass = PassAnyValue
		case p.Data == AnyData:
			ps.Pass = PassAny
		case p.Value:
			ps.Pass = PassValue
			a.attributes(ps, p)

			if t := ps.Type; t.Kind != Invalid && !valueType(t, p) {
				a.report("VALUEDESC", p.Pos, t.String())

				ps.broken = true
			}
		case p.Bounds != nil && (p.RunTimeBounds || slices.ContainsFunc(p.Bounds, func(b Bound) bool { return b.Star })):
			a.attributes(ps, p)

			if !ps.broken {
				a.starArray(ps, p, p.Pos)
			}
		default:
			a.attributes(ps, p)

			if p.Bounds != nil && !ps.broken {
				a.layoutArray(ps, p)
			}
		}

		if ps.broken || ps.Pass == PassAny || ps.Pass == PassAnyValue {
			ps.Type = invalid // ANY has no type of its own
		}

		sig.Params = append(sig.Params, ps)
	}

	if set.Returns != nil {
		sig.Written = true
		a.resultOf(sig, set.Returns, set.Returns.Pos, nil)
	}

	return sig
}

// structureDescriptors is how many of the descriptors, from the first,
// describe one parameter: the first, and each after it whose level number
// is greater than the first's.
func structureDescriptors(params []*Attributes) int {
	n := 1

	for n < len(params) && params[n].Level > params[0].Level {
		n++
	}

	return n
}

// structureParameter makes a structure parameter of a declared entry from
// its descriptors, the level-1 descriptor first: a structure whose names
// are its members' places (a descriptor names nothing), built from the
// level numbers as a DECLARE's structure is, and settled and laid out as
// a procedure's structure parameter is. So a call passes a structure
// argument by reference, if it has the parameter's shape, as it does to an
// internal procedure (13.1.8.1: "the corresponding parameter descriptor or
// declaration must be identical, in terms of structure levels, members'
// sizes, and members' data types"). The members aren't entered among the
// block's names: no reference can reach them.
func (a *analyzer) structureParameter(name string, block *Block, params []*Attributes) *Symbol {
	major := &Symbol{Name: name, Class: Variable, Pos: params[0].Pos, Parameter: true, Block: block,
		Declared: params[0], Attributes: params[0]}
	major.Member = &Member{Major: major, Level: 1, Depth: 1}

	open := []*Symbol{major}

	for i, p := range params[1:] {
		for open[len(open)-1].Member.Level >= p.Level {
			open = open[:len(open)-1]
		}

		parent := open[len(open)-1]
		m := &Symbol{Name: fmt.Sprintf("member %d", i+1), Class: Variable, Pos: p.Pos, Block: block,
			Declared: p, Attributes: p}
		m.Member = &Member{Major: major, Parent: parent, Level: p.Level, Depth: parent.Member.Depth + 1}
		parent.Member.Members = append(parent.Member.Members, m)
		open = append(open, m)
	}

	a.settleStructure(major)

	if major.broken {
		major.Type = invalid
	}

	return major
}

// pairUse is the message for a LABEL, ENTRY, or POINTER value used with
// something else: POINTERUSE when either is a pointer, ENTRYUSE an ENTRY
// value, else LABELUSE.
func pairUse(x, y Type) string {
	switch {
	case x.Kind == AreaValue || y.Kind == AreaValue:
		return "AREAUSE"
	case x.IsLocator() || y.IsLocator():
		return "POINTERUSE"
	case x.Kind == FileValue || y.Kind == FileValue:
		return "FILEUSE"
	case x.Kind == EntryValue || y.Kind == EntryValue:
		return "ENTRYUSE"
	}

	return "LABELUSE"
}

// PassMode is how an argument goes to a declared entry's parameter (13.2.2).
type PassMode int

const (
	// PassDefault is PL/I's way: by reference (a dummy for anything but a
	// variable of the parameter's type), a CHARACTER(*)'s by descriptor.
	PassDefault PassMode = iota

	// PassValue is VALUE with a type: the argument converted to it, a
	// longword in the argument list.
	PassValue

	// PassAnyValue is ANY VALUE: a longword, the argument made FIXED
	// BINARY(31), BIT(32) ALIGNED, or ENTRY by UG 14.2's table.
	PassAnyValue

	// PassAny is ANY: by reference, any variable; a constant or an
	// expression a dummy by UG 14.3.3.2's table; DESCRIPTOR(x) by
	// descriptor.
	PassAny
)

// valueType reports whether a VALUE parameter's type can be passed in a
// longword (13.2.2.1): FIXED BINARY(31), BIT(32) ALIGNED, ENTRY (whose
// value is then its routine's address alone), POINTER, or OFFSET.
func valueType(t Type, set *Attributes) bool {
	switch t.Kind {
	case FixedBinary:
		return t.Precision == MaxBinary && t.Scale == 0
	case Bit:
		return t.Length == 32 && set.Aligned
	case EntryValue, PointerValue, OffsetValue:
		return true
	}

	return false
}

// valueArgument matches a written argument to a VALUE or ANY VALUE
// parameter: a longword. ANY VALUE makes FIXED BINARY and FIXED
// DECIMAL(p,0) FIXED BINARY(31), a bit string BIT(32) ALIGNED, and keeps an
// ENTRY, POINTER, or OFFSET value (UG 14.2's table: so ADDR(BUFFER) goes
// to $QIO's P1 as the User's Guide's 19-6 passes it); anything else is
// BADANYARG. An ENTRY value so passed is its
// routine's address alone: an internal procedure that needs its static
// link can't be passed this way (NOLINK, judged once every block's
// references are known).
func (a *analyzer) valueArgument(x ast.Expr, p *Symbol) (*Argument, bool) {
	v := a.expr(x)
	vt := v.Type()
	arg := &Argument{Value: v, Param: p, ByValue: true}

	if vt.Kind == Invalid {
		return arg, false
	}

	to := p.Type

	if p.Pass == PassAnyValue {
		switch {
		case vt.Kind == FixedBinary, vt.Kind == FixedDecimal && vt.Scale == 0:
			to = Binary(MaxBinary)
		case vt.Kind == Bit:
			to = Bits(32)
		case vt.Kind == EntryValue:
			to = entryType
		case vt.IsLocator():
			to = vt
		default:
			a.report("BADANYARG", v.Position(), Expression(v))

			return arg, false
		}
	}

	converted, ok := a.convertTo(v, to, v.Position(), "")
	arg.Value, arg.As = converted, &to

	if ec, isConst := v.(*EntryConst); isConst && ec.Proc != nil {
		a.linkChecks = append(a.linkChecks, ec)
	}

	return arg, ok
}

// anyArgument matches a written argument to an ANY parameter (13.2.2.2,
// 13.2.2.3): a variable by reference, whatever its type (a bit string
// only if ALIGNED: BADANYARG); DESCRIPTOR(x) by descriptor; a constant or
// an expression a dummy, of FIXED BINARY(31) for FIXED BINARY or FIXED
// DECIMAL(p,0), BIT ALIGNED for a bit string, a fixed string of its
// length for CHARACTER VARYING, else its own type (UG 14.3.3.2).
func (a *analyzer) anyArgument(x ast.Expr, p *Symbol) (*Argument, bool) {
	desc := false

	if call, ok := x.(*ast.Apply); ok && a.isBuiltinRef(call.Fn, "DESCRIPTOR") {
		if len(call.Args) != 1 {
			a.report("BUILTINARGS", call.Position(), "DESCRIPTOR", "1 argument")

			return &Argument{Param: p}, false
		}

		desc, x = true, call.Args[0]
	}

	v := a.aggregateStarOK(x)

	// DESCRIPTOR of a whole connected array of scalars: a class A
	// descriptor, as a parameter with * bounds is given (13.2.2.3).
	if desc && isWhole(v) && v.Type().Kind != Structure && !inherits(nodeOf(v)) && !unconnected(v) && !v.Type().IsPair() {
		return &Argument{Value: v, Param: p, ByRef: true, ArrayDesc: true}, true
	}

	vt := v.Type()
	arg := &Argument{Value: v, Param: p, ByDesc: desc}

	switch {
	case vt.Kind == Invalid:
		return arg, false
	case desc && (isAggregate(v) || vt.Kind == Structure || vt.IsPair() || vt.Kind == Picture):
		a.notImpl(v.Position(), "DESCRIPTOR of "+vt.String())

		return arg, false
	case isAggregate(v) || vt.Kind == Structure:
		arg.ByRef = true

		return arg, true
	case isVariable(v) && vt.Kind == Bit && !aligned(v):
		a.report("BADANYARG", v.Position(), Expression(v))

		return arg, false
	case isVariable(v) && symbolic(v) == nil:
		arg.ByRef = true

		return arg, true
	}

	as := vt

	switch {
	case vt.Kind == FixedBinary, vt.Kind == FixedDecimal && vt.Scale == 0:
		as = Binary(MaxBinary)
	case vt.Kind == Character && vt.Varying:
		as = starChar
	}

	if desc && as.Star {
		as = vt // DESCRIPTOR of a VARYING value describes it as VARYING
	}

	arg.As = &as

	if as.Star || as == vt {
		return arg, true
	}

	converted, ok := a.convertTo(v, as, v.Position(), "")
	arg.Value = converted

	return arg, ok
}

// aligned reports whether a bit-string variable is ALIGNED.
func aligned(v Expr) bool {
	sym := nodeOf(v)

	return sym != nil && sym.Attributes != nil && sym.Attributes.Aligned
}

// symbolic reports whether a reference is to a VALUE variable, which has
// no storage to pass by reference.
func symbolic(v Expr) *Symbol {
	if r, ok := v.(*Ref); ok && r.Sym.Home() == ValueHome {
		return r.Sym
	}

	return nil
}

// isBuiltinRef reports whether e names the built-in name: undeclared, or
// declared BUILTIN.
func (a *analyzer) isBuiltinRef(e ast.Expr, name string) bool {
	n, ok := e.(*ast.Name)
	if !ok || n.Name != name {
		return false
	}

	sym := a.block.Find(name)

	return sym == nil || sym.Class == Builtin
}

// upLevel notes that the block being analyzed uses sym, which may need the
// frame of the block that declares it: a variable in a frame, a label, or
// an internal procedure (whose call needs its parent's frame). Each block
// from this one out to that one needs its static link (Block.UsesLink).
func (a *analyzer) upLevel(sym *Symbol) {
	if a.block == nil || sym.Block == nil || sym.Block.Kind == FileBlock {
		return
	}

	switch {
	case sym.Class == Entry && sym.Proc != nil, sym.Class == Label:
	case sym.Class == Variable && (sym.Parameter || sym.Home() == FrameHome):
	default:
		return
	}

	for b := a.block; b != nil && b != sym.Block; b = b.Parent {
		b.UsesLink = true
	}
}

// checkLinks reports each internal procedure passed by value that needs
// its static link (NOLINK): the routine VMS or another language calls
// knows nothing of the link.
func (a *analyzer) checkLinks() {
	for _, ec := range a.linkChecks {
		if ec.Proc.UsesLink {
			a.report("NOLINK", ec.Pos, ec.Callee.Name())
		}
	}
}

// establishers are the LIB$ routines that put a condition handler in
// their caller's frame, or take it away.
var establishers = map[string]bool{"LIB$ESTABLISH": true, "LIB$REVERT": true}

// establishCall is a call of LIB$ESTABLISH or LIB$REVERT: its block,
// where it stands, and which.
type establishCall struct {
	block *Block
	pos   source.Pos
	name  string
}

// checkEstablish warns of each LIB$ESTABLISH or LIB$REVERT called in a
// block that has a condition handler of its own at 0(FP), where both put
// theirs (ESTABLISH, govax's rule: the User's Guide's 17.1 allows
// LIB$ESTABLISH, but its rule is on a page the scan lacks): a
// block with ON statements, whose ON-units PLIG$HANDLER finds, or the
// main procedure, whose PLIG$MAIN_HANDLER gives PL/I's default handling.
// The routine's handler replaces PL/I's, or PL/I's, at the next ON
// statement, replaces it. A handler established in a block of its own (a
// begin block or a procedure) has its own frame.
func (a *analyzer) checkEstablish() {
	for _, c := range a.establishes {
		if c.block != nil && c.block.OnTableSize() > 0 {
			a.report("ESTABLISH", c.pos, c.name)
		}
	}
}
