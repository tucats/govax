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
	case t.Kind == FixedBinary, t.Kind == LabelValue:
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
func (b *Block) HiddenResult() bool {
	return b.ResultBy != NoResult && b.ResultBy != ResultInRegisters
}

// returnsOf types a procedure's RETURNS descriptor (13.1.7): one scalar
// (RETLENGTH for an array, a structure, or an area), not ANY (RETANY),
// with a * extent only as CHARACTER(*) (RETSTAR). The block's Returns,
// ResultBy, and Result are set if it is good.
func (a *analyzer) returnsOf(b *Block) {
	if b.returns == nil {
		return
	}

	who := "the returns descriptor"
	d := a.mergeAttributes(who, b.returnsPos, 0, nil, b.returns)

	switch {
	case d.Broken:
		return
	case d.Data == AnyData:
		a.report("RETANY", d.word(fieldData).Pos)

		return
	case d.Dims != nil || d.Data == AreaData || d.Like != nil:
		a.report("RETLENGTH", b.returnsPos)

		return
	}

	set := a.complete(who, d, asReturns)
	if set.Broken {
		return
	}

	if set.StarExtent && (set.Data != CharacterData || set.Varying) {
		a.report("RETSTAR", b.returnsPos)

		return
	}

	sym := &Symbol{Name: "$RESULT", Class: Variable, Pos: b.returnsPos, Block: b, Declared: d}
	a.attributes(sym, set)

	if sym.Type.Kind == Invalid {
		return
	}

	b.ResultBy = mechanismOf(sym.Type, set.Aligned)
	sym.Parameter = b.HiddenResult()
	b.Result = sym
	b.Returns = &sym.Type
}

// functionRef analyzes a reference to an internal procedure with
// arguments, F(...) (13.1.5): a function's invocation, of its RETURNS type
// (SUBROUT if the procedure has none). A RETURNS(CHARACTER(*)) value is
// copied to the stack, so it may stand only where such strings may.
func (a *analyzer) functionRef(sym *Symbol, name *ast.Name, written []ast.Expr, pos source.Pos) Expr {
	proc := sym.Proc

	if proc.ResultBy == NoResult {
		if proc.returns == nil {
			a.report("SUBROUT", name.Pos, name.Name)
		}

		return &broken{pos: pos}
	}

	args, good := a.arguments(name.Name, name.Pos, proc, written)
	if !good {
		return &broken{pos: pos}
	}

	t := *proc.Returns
	if proc.ResultBy == ResultByDynamicDescriptor {
		if !a.needStack(pos, "a reference to a function that returns CHARACTER(*)") {
			return &broken{pos: pos}
		}

		t = VaryingChar(MaxLength)
	}

	return &FuncCall{Proc: proc, Args: args, T: t, Pos: pos}
}

// returnStmt analyzes RETURN (13.1.6): from a function, with its value
// (NORETVAL without one) converted to the RETURNS type (RETVALCVT warns of
// a conversion between kinds of value, BADRETVAL refuses an impossible
// one); from a subroutine, without one (RETVAL).
func (a *analyzer) returnStmt(base StmtBase, s *ast.Return) Stmt {
	proc := a.procedureOf(a.block)
	stmt := &Return{StmtBase: base}

	switch {
	case proc.returns == nil && s.Value != nil:
		a.report("RETVAL", s.Value.Position())

		return nil
	case proc.returns == nil:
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
	case (from.Kind == LabelValue) != (to.Kind == LabelValue), isAggregate(value), from.Kind == Structure:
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
	case *Shared:
		return false // already computed once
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
