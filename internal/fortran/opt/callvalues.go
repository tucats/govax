package opt

import "github.com/tucats/govax/internal/fortran/ir"

// Call values: a function's value used where the call left it.
//
//	      IF (IS_REAL(V)) N = N + 1
//	      K = K + LENGTH(S)
//
// A function leaves its value in R0 (R0 and R1 for a REAL*8). Lowering
// stores it in a temporary first, since in general anything may come
// between the call and the value's use:
//
//	      CALLS   #1,G^IS_REAL
//	      MOVL    R0,S.$T1            ; the value, to a temporary
//	      BLBC    S.$T1,S.$2          ; and read back from it
//
// Very often nothing does come between. The value has one use, in the very
// next statement, and that statement's code is a single instruction that
// can name R0 as easily as the temporary:
//
//	      CALLS   #1,G^IS_REAL
//	      BLBC    R0,S.$2
//
// That is an instruction and two memory references fewer for each call
// (or, if the temporary was in a register, an instruction, and one register
// fewer for the routine to save).
//
// # The two forms
//
// The pass looks at each call whose value goes to a cell that can die
// (deadcode.go), and at the statement or the block's end right after it.
//
// If that statement only copies the value to a place, K = F(X), the call
// stores its value in the place itself: the call's Result becomes K, and
// the copy goes. This is right for a value of any type.
//
// Otherwise the statement may read the value from R0 itself, an ir.CallValue
// in place of the temporary's load, if the instruction that reads it is the
// first thing the statement's code does. R0 is the first register the code
// generator takes when it needs one, and any instruction may be the one
// that changes it, so the pass allows only forms it knows are safe:
//
//   - a branch on the value, on its opposite, or on a comparison of it with
//     a constant or a plain variable; or an .AND. or .OR. whose first test is
//     one of those (the rest is computed afterwards, when R0 no longer
//     matters);
//   - an arithmetic IF on the value;
//   - an assignment to a plain variable of the value converted, or of the
//     sum, difference, or product of the value and a constant or a plain
//     variable.
//
// "Plain" means reached without a register: a variable or a constant with
// no subscript, or what a dummy argument points at.
//
// In both forms the temporary's value must have no other reader: it must be
// dead after the statement (liveness, deadcode.go), and the statement must
// name it once.

// CallValues is the pass.
func CallValues(r *ir.Routine) {
	if len(r.Blocks) == 0 {
		return
	}

	// Each change makes liveness stale for the block it is in only where the
	// temporary is concerned, and a temporary changed isn't looked at again,
	// so one analysis serves the whole pass.
	d := newLiveness(r)
	d.solve()

	index := map[*ir.Cell]int{}
	for i, c := range d.s.dying {
		index[c] = i
	}

	expressions := ir.ExpressionBlocks(r)

	for _, b := range d.g.Order {
		if expressions[b] {
			continue
		}

		// after[i] is what is live after statement i (after the terminator,
		// for the number past the last statement).
		after := make([]liveSet, len(b.Stmts)+1)
		live := d.atEnd(b)
		after[len(b.Stmts)] = append(liveSet(nil), live...)
		d.through(d.s.TermEffects(b.End), live)

		for i := len(b.Stmts) - 1; i >= 0; i-- {
			after[i] = append(liveSet(nil), live...)
			d.through(d.s.StmtEffects(b.Stmts[i]), live)
		}

		for i := 0; i < len(b.Stmts); i++ {
			call, ok := b.Stmts[i].(*ir.Call)
			if !ok || call.Result == nil || !wholeCell(call.Result) || call.Result.T != call.Result.Cell.T {
				continue
			}

			temp := call.Result.Cell

			n, dying := index[temp]
			if !dying || call.Result.Cell.Size != call.Result.T.Size() {
				continue
			}

			// The value must be dead after the next statement, or after the
			// terminator if the call is the block's last statement.
			if after[i+1][n] {
				continue
			}

			if i+1 < len(b.Stmts) {
				if useInStatement(call, b.Stmts[i+1], temp) == copied {
					// The copy went into the call's Result. What is live after
					// each statement from here on is as it was, one place
					// along; and the call is looked at again, since what now
					// follows it may read the value from R0.
					b.Stmts = append(b.Stmts[:i+1], b.Stmts[i+2:]...)
					after = append(after[:i+1], after[i+2:]...)
					i--
				}

				continue
			}

			if useInTerminator(b.End, temp) {
				call.Result = nil
			}
		}
	}

	// A temporary no statement names any more leaves $LOCAL, as it does
	// when DeadCode empties one.
	removeUnusedCells(r)
}

// loadOf reports whether e is a load of the whole of cell c.
func loadOf(e ir.Expr, c *ir.Cell) bool {
	l, ok := e.(*ir.Load)

	return ok && wholeCell(l.Mem) && l.Mem.Cell == c && l.Mem.T == c.T
}

// plain reports whether e is an operand the code generator reaches without
// taking a register: a constant, or a place with no subscript and no
// computed address (a variable, a register cell, what a dummy argument
// points at), which doesn't mention the cell c.
func plain(e ir.Expr, c *ir.Cell) bool {
	switch e := e.(type) {
	case *ir.Const:
		return true
	case *ir.Load:
		return plainPlace(e.Mem, c)
	}

	return false
}

// plainPlace reports whether m is a place reached without a register that
// isn't in the cell c.
func plainPlace(m *ir.Mem, c *ir.Cell) bool {
	return m.Index == nil && m.Ptr == nil && m.Cell != c && (m.Param == nil || m.Offset == 0)
}

// countLoads is how many times e reads the cell c, in any way.
func countLoads(e ir.Expr, c *ir.Cell) int {
	n := 0
	w := memWalker{visit: func(m *ir.Mem, _ memRole, _ bool) {
		if m.Cell == c {
			n++
		}
	}}
	w.expr(e)

	return n
}

// valueOf is the expression that reads what the call just left in R0, of
// the cell c's type.
func valueOf(c *ir.Cell) ir.Expr {
	return &ir.CallValue{T: c.T}
}

// What useInStatement did.
const (
	unused = iota // nothing: the statement isn't one of the forms
	copied        // the call's Result is now the statement's place, and the statement must go
	read          // the statement reads the value from R0
)

// useInStatement makes the statement st, which follows call, use the
// call's value where it is, if it is one of the forms at the top of the
// file, and returns what it did.
func useInStatement(call *ir.Call, st ir.Stmt, temp *ir.Cell) int {
	a, ok := st.(*ir.Assign)
	if !ok {
		return unused
	}

	// The place stored into can't be found through the temporary.
	if countMentions(a.Dst, temp) != 0 {
		return unused
	}

	// K = F(X): the call stores into K itself. The place's address is found
	// after the call either way.
	if loadOf(a.Src, temp) && a.Dst.T == temp.T {
		call.Result = a.Dst

		return copied
	}

	if !plainPlace(a.Dst, temp) || (a.Dst.Cell != nil && a.Dst.Cell.Register != 0) {
		return unused
	}

	// The other operand must be plain, which a second read of the temporary
	// isn't (plain), so the value is read once.
	op, ok := a.Src.(*ir.Op)
	if !ok {
		return unused
	}

	switch {
	case op.Op == ir.Cvt && loadOf(op.X, temp):
		a.Src = &ir.Op{Op: op.Op, T: op.T, X: valueOf(temp)}

	case op.Op != ir.Add && op.Op != ir.Sub && op.Op != ir.Mul:
		return unused

	case loadOf(op.X, temp) && plain(op.Y, temp):
		a.Src = &ir.Op{Op: op.Op, T: op.T, X: valueOf(temp), Y: op.Y}

	case loadOf(op.Y, temp) && plain(op.X, temp):
		a.Src = &ir.Op{Op: op.Op, T: op.T, X: op.X, Y: valueOf(temp)}

	default:
		return unused
	}

	// K = K + F(X) is still an operation on K's own value, as InPlace says.
	call.Result = nil

	return read
}

// countMentions is how many times finding the place m names the cell c.
func countMentions(m *ir.Mem, c *ir.Cell) int {
	n := 0
	w := memWalker{visit: func(m *ir.Mem, _ memRole, _ bool) {
		if m.Cell == c {
			n++
		}
	}}
	w.use(m, roleWrite)

	return n
}

// useInTerminator makes the block's end t, which follows the call, use the
// call's value where it is, if it is one of the forms at the top of the
// file, and reports whether it did.
func useInTerminator(t ir.Terminator, temp *ir.Cell) bool {
	switch t := t.(type) {
	case *ir.Branch:
		if countLoads(t.Cond, temp) != 1 {
			return false
		}

		if cond, ok := firstTest(t.Cond, temp); ok {
			t.Cond = cond

			return true
		}

	case *ir.Sign:
		if loadOf(t.Value, temp) {
			t.Value = valueOf(temp)

			return true
		}
	}

	return false
}

// firstTest is the condition e with its first test, the one a branch's code
// makes before any other, reading the call's value from R0, if that test is
// of the temporary alone or against a plain operand; ok is false otherwise.
// .NOT., .AND., and .OR. are looked through on their first operand's side,
// which is the side the code generator tests first.
func firstTest(e ir.Expr, temp *ir.Cell) (ir.Expr, bool) {
	switch e := e.(type) {
	case *ir.Load:
		if loadOf(e, temp) {
			return valueOf(temp), true
		}

	case *ir.Cmp:
		switch {
		case loadOf(e.X, temp) && plain(e.Y, temp):
			return &ir.Cmp{Op: e.Op, X: valueOf(temp), Y: e.Y}, true
		case loadOf(e.Y, temp) && plain(e.X, temp):
			return &ir.Cmp{Op: e.Op, X: e.X, Y: valueOf(temp)}, true
		}

	case *ir.Op:
		switch e.Op {
		case ir.Not:
			if x, ok := firstTest(e.X, temp); ok {
				return &ir.Op{Op: e.Op, T: e.T, X: x}, true
			}
		case ir.And, ir.Or:
			if x, ok := firstTest(e.X, temp); ok {
				return &ir.Op{Op: e.Op, T: e.T, X: x, Y: e.Y}, true
			}
		}
	}

	return nil, false
}
