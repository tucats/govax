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
// a procedure must return what its PROCEDURE statement does, so that one
// RETURN statement suits them all (an entry point returning another type,
// converted by RETURN as the entry used, is NOTIMPL): they share the
// procedure's $RESULT.
func (a *analyzer) entryReturns(b *Block) {
	for _, ep := range b.Entries {
		a.returnsOf(&ep.Signature, b)

		same := ep.Written == b.Written
		if same && b.Returns != nil && ep.Returns != nil {
			same = *b.Returns == *ep.Returns && b.ResultBy == ep.ResultBy
		}

		if !same {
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
// each a parameter of its own, and its RETURNS (13.2.1). A descriptor of a
// structure, or with ANY or VALUE, is NOTIMPL (a structure's leaves the
// signature with no parameters).
func (a *analyzer) declaredSig(sym *Symbol, set *Attributes) *Signature {
	sig := &Signature{}

	// A structure's descriptor is a level-1 descriptor and its members'.
	for _, p := range set.Params {
		if p.Level > 0 {
			a.notImpl(p.Pos, "a structure's parameter descriptor")

			return sig
		}
	}

	for i, p := range set.Params {
		ps := &Symbol{Name: fmt.Sprintf("parameter %d of %s", i+1, sym.Name), Class: Variable, Pos: p.Pos,
			Parameter: true, Block: sym.Block, Declared: p}

		switch {
		case p.Broken:
			ps.broken = true
		case p.Data == AnyData:
			a.notImpl(p.Pos, "ANY in a parameter descriptor")

			ps.broken = true
		case p.Value:
			a.notImpl(p.Pos, "VALUE in a parameter descriptor")

			ps.broken = true
		case p.Bounds != nil && (p.RunTimeBounds || slices.ContainsFunc(p.Bounds, func(b Bound) bool { return b.Star })):
			a.notImpl(p.Pos, "an array parameter descriptor with * bounds")

			ps.broken = true
		default:
			a.attributes(ps, p)

			if p.Bounds != nil && !ps.broken {
				a.layoutArray(ps, p)
			}
		}

		if ps.broken {
			ps.Type = invalid
		}

		sig.Params = append(sig.Params, ps)
	}

	if set.Returns != nil {
		sig.Written = true
		a.resultOf(sig, set.Returns, set.Returns.Pos, nil)
	}

	return sig
}

// pairUse is the message for a LABEL or ENTRY value used with something
// else: ENTRYUSE when either is an ENTRY value, else LABELUSE.
func pairUse(x, y Type) string {
	if x.Kind == EntryValue || y.Kind == EntryValue {
		return "ENTRYUSE"
	}

	return "LABELUSE"
}
