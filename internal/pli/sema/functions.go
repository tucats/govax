package sema

import (
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Functions (13.1.5–13.1.7; Phase 125's A.8). A procedure with the RETURNS
// option is a function: it is invoked by a function reference, F(X), and
// each of its RETURN statements gives a value, converted to the RETURNS
// type. A procedure without RETURNS is a subroutine, invoked by CALL.
//
// Where the value goes is the VAX calling standard's choice, by its type
// (ResultMechanism):
//
//	FIXED BINARY, FLOAT (F, D, G), ALIGNED BIT(n≤32), LABEL   R0, or R0:R1
//	FIXED DECIMAL, FLOAT (H), CHARACTER(n), BIT, PICTURE      a hidden first
//	                                                         argument, the
//	                                                         address of the
//	                                                         caller's temporary
//	CHARACTER(n) VARYING                                     a hidden class VS
//	                                                         descriptor of it
//	CHARACTER(*)                                             a hidden class D
//	                                                         descriptor, which
//	                                                         the function fills
//
// Inside the function, the value's place is a symbol of its own, the
// block's Result: a frame variable the routine's return loads into R0:R1,
// or a parameter the hidden argument's address reaches. RETURN(e) is the
// assignment of e to it, then the return; a RETURN in a begin block
// reaches it through the static link, as any variable of the procedure.

// ResultMechanism is how a function's value comes back to its caller.
type ResultMechanism int

const (
	// NoResult: a subroutine.
	NoResult ResultMechanism = iota

	// ResultInRegisters: R0, or R0:R1 for a value of eight bytes.
	ResultInRegisters

	// ResultByReference: a hidden first argument, the address of a
	// temporary of the RETURNS type that the caller makes.
	ResultByReference

	// ResultByVaryingDescriptor: a hidden first argument, a class VS
	// descriptor of the caller's CHARACTER VARYING temporary.
	ResultByVaryingDescriptor

	// ResultByDynamicDescriptor: a hidden first argument, a class D
	// descriptor the caller makes empty, filled by the function with
	// LIBRTL's STR$COPY_R and freed by the caller with STR$FREE1_DX once
	// it has copied the string: RETURNS(CHARACTER(*)).
	ResultByDynamicDescriptor
)

// mechanismOf is where a value of type t comes back; aligned is whether a
// bit string is ALIGNED.
func mechanismOf(t Type, aligned bool) ResultMechanism {
	switch {
	case t.Kind == FixedBinary, t.IsPair(), t.IsLocator():
		return ResultInRegisters
	case t.IsFloat() && t.Format != vaxfloat.H:
		return ResultInRegisters
	case t.Kind == Bit && aligned && !t.Varying && t.Length <= 32:
		return ResultInRegisters
	case t.Star:
		return ResultByDynamicDescriptor
	case t.Kind == Character && t.Varying:
		return ResultByVaryingDescriptor
	}

	return ResultByReference
}

// HiddenResult reports whether the function's value comes back through a
// hidden first argument, so its parameters' arguments start at the second.
func (s *Signature) HiddenResult() bool {
	return s.ResultBy != NoResult && s.ResultBy != ResultInRegisters
}

// returnsOf types a procedure's or ENTRY statement's RETURNS descriptor
// (13.1.7): one scalar (RETLENGTH for an array, a structure, or an area),
// not ANY (RETANY), with a * extent only as CHARACTER(*) (RETSTAR). The
// signature's Returns, ResultBy, and Result are set if it is good, Result
// a symbol of owner, the procedure.
func (a *analyzer) returnsOf(sig *Signature, owner *Block) {
	if sig.returns == nil {
		return
	}

	sig.Written = true
	who := "the returns descriptor"
	d := a.mergeAttributes(who, sig.returnsPos, 0, nil, sig.returns)

	switch {
	case d.Broken:
		return
	case d.Dims != nil || d.Data == AreaData || d.Like != nil:
		a.report("RETLENGTH", sig.returnsPos)

		return
	case d.Data == AnyData:
	default:
		d = a.complete(who, d, asReturns)
	}

	a.resultOf(sig, d, sig.returnsPos, owner)
}

// resultOf gives a signature the RETURNS type of a completed returns
// descriptor, checking what completion doesn't: ANY (RETANY) and a *
// extent (RETSTAR). owner is the procedure whose $RESULT it is, nil for a
// declared entry's.
func (a *analyzer) resultOf(sig *Signature, set *Attributes, pos source.Pos, owner *Block) {
	switch {
	case set.Broken:
		return
	case set.Data == AnyData:
		a.report("RETANY", pos)

		return
	case set.StarExtent && (set.Data != CharacterData || set.Varying):
		a.report("RETSTAR", pos)

		return
	}

	sym := &Symbol{Name: "$RESULT", Class: Variable, Pos: pos, Block: owner, Declared: set}
	a.attributes(sym, set)

	if sym.Type.Kind == Invalid {
		return
	}

	sig.ResultBy = mechanismOf(sym.Type, set.Aligned)
	sym.Parameter = sig.HiddenResult()
	sig.Result = sym
	sig.Returns = &sym.Type
}

// functionRef analyzes a reference with arguments to an entry, F(...)
// (13.1.5): a function's invocation, of its RETURNS type (SUBROUT if it
// has none). A RETURNS(CHARACTER(*)) value is copied to the stack, so it
// may stand only where such strings may.
func (a *analyzer) functionRef(sym *Symbol, name *ast.Name, written []ast.Expr, pos source.Pos) Expr {
	callee, ok := a.calleeOf(sym, name)
	if !ok {
		return &broken{pos: pos}
	}

	return a.invoke(callee, name, written, pos)
}

// invoke is a function reference's invocation of callee, named by name,
// with its written arguments: of the callee's RETURNS type.
func (a *analyzer) invoke(callee Callee, name *ast.Name, written []ast.Expr, pos source.Pos) Expr {
	sig := callee.Sig

	if sig.ResultBy == NoResult {
		if !sig.Written {
			a.report("SUBROUT", name.Pos, name.Name)
		}

		return &broken{pos: pos}
	}

	args, good := a.arguments(name.Name, name.Pos, sig, written)
	if !good {
		return &broken{pos: pos}
	}

	t := *sig.Returns
	if sig.ResultBy == ResultByDynamicDescriptor {
		if !a.needStack(pos, "a reference to a function that returns CHARACTER(*)") {
			return &broken{pos: pos}
		}

		t = VaryingChar(MaxLength)
	}

	return &FuncCall{Callee: callee, Args: args, T: t, Pos: pos}
}

// returnStmt analyzes RETURN (13.1.6): from a function, with its value
// (NORETVAL without one) converted to the RETURNS type (RETVALCVT warns of
// a conversion between kinds of value, BADRETVAL refuses an impossible
// one); from a subroutine, without one (RETVAL).
func (a *analyzer) returnStmt(base StmtBase, s *ast.Return) Stmt {
	if a.inOnUnit {
		a.report("RETURNON", base.Pos)

		return nil
	}

	proc := a.procedureOf(a.block)
	stmt := &Return{StmtBase: base}

	switch {
	case !proc.Written && s.Value != nil:
		a.report("RETVAL", s.Value.Position())

		return nil
	case !proc.Written, proc.Mixed && s.Value == nil:
		return stmt
	case s.Value == nil:
		a.report("NORETVAL", base.Pos)

		return nil
	case proc.Result == nil:
		// The RETURNS descriptor was wrong, and reported.
		return nil
	}

	a.stackOK = true
	defer func() { a.stackOK = false }()

	value := a.expr(s.Value)
	from, to := value.Type(), proc.Result.Type

	switch {
	case from.Kind == Invalid:
		return nil
	case from.Noncomputational() != to.Noncomputational(),
		from.Noncomputational() && from.Kind != to.Kind && !(from.IsLocator() && to.IsLocator()),
		isAggregate(value), from.Kind == Structure:
		a.report("BADRETVAL", value.Position(), from.String(), to.String())

		return nil
	}

	if to.Star {
		// CHARACTER(*): the value's own string, whatever its length.
		if from.Kind != Character {
			value, _ = a.convertTo(value, Char(TextLength(from)), value.Position(), "RETVALCVT")
		}

		stmt.Value = value
		stmt.Target = &Ref{Sym: proc.Result, Pos: value.Position()}

		return stmt
	}

	converted, ok := a.convertTo(value, to, value.Position(), "RETVALCVT")
	if !ok {
		return nil
	}

	stmt.Value = converted
	stmt.Target = &Ref{Sym: proc.Result, Pos: value.Position()}

	return stmt
}

// procedureOf is the procedure a block is, or is in: a begin block's
// RETURN returns from it (13.1.6).
func (a *analyzer) procedureOf(b *Block) *Block {
	for b.Kind == BeginBlock {
		b = b.Parent
	}

	return b
}

// hasCall reports whether an expression has a function reference in it,
// which must be computed once wherever the tree repeats it (Shared).
func hasCall(e Expr) bool {
	some := func(es ...Expr) bool {
		for _, x := range es {
			if x != nil && hasCall(x) {
				return true
			}
		}

		return false
	}

	switch e := e.(type) {
	case *FuncCall:
		return true
	case *Shared, *Placed:
		return false // already computed once
	case *ComplexOp:
		return true // a call
	case *Pair:
		return some(e.Re, e.Im)
	case *Part:
		return some(e.Of)
	case *Elem:
		return some(e.Subscripts...)
	case *Unary:
		return some(e.Operand)
	case *Arith:
		return some(e.Left, e.Right)
	case *Power:
		return some(e.Base, e.Exponent)
	case *Convert:
		return some(e.Operand)
	case *BuiltinCall:
		return some(e.Args...)
	case *Compare:
		return some(e.Left, e.Right)
	case *Logical:
		return some(e.Left, e.Right)
	case *Concat:
		return some(e.Left, e.Right)
	case *Substr:
		return some(e.String, e.Start, e.Length)
	case *Unspec:
		return some(e.Of)
	case *StringOf:
		return some(e.Of)
	case *StringLength:
		return some(e.Of)
	}

	return false
}
