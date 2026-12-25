package opt

import "github.com/tucats/govax/internal/pli/ir"

// rewriter changes the values a statement reads, in place: each value
// tree, bottom up, goes through value, and each place a statement reads
// or writes through mem first. A pass gives the two functions; either may
// be nil. Only what a statement reads is rewritten (a place's index, bit
// position, and frame are read even when the place is written), never
// which place it writes, unless the place is reached through an address
// (mem then sees the slot holding the address, which is read).
//
// Statements a condition runs first (Cmp's Before) and a When's own are
// rewritten only if inner is set: a pass that reasons about what holds at
// a statement can't reason about statements run inside it, conditionally.
type rewriter struct {
	value func(ir.Value) ir.Value
	mem   func(ir.Mem) ir.Mem
	inner bool

	// writes makes mem see every place written too, not only those
	// reached through an address: for a pass that moves a slot.
	writes bool

	// stored, if it isn't nil, is given each place a statement stores
	// into directly (not through an address), in place of mem: for a
	// pass that must tell a slot's value being read from its being
	// replaced, as in I = I + 1, which does both (webs.go).
	stored func(ir.Mem) ir.Mem
}

// val rewrites a value tree.
func (rw *rewriter) val(v ir.Value) ir.Value {
	switch x := v.(type) {
	case nil:
		return nil
	case *ir.Load:
		x.From = rw.readMem(x.From)
	case *ir.Addr:
		// The address of a place reached through an address reads the
		// slot holding that address.
		x.Of = rw.positionOf(x.Of)
		if x.Of.Deferred && rw.mem != nil {
			x.Of = rw.mem(x.Of)
		}
	case *ir.Op:
		x.Left = rw.val(x.Left)
		x.Right = rw.val(x.Right)
	case *ir.Wide:
		x.Left = rw.val(x.Left)
		x.Right = rw.val(x.Right)
	case *ir.Convert:
		x.From = rw.val(x.From)
	case *ir.Field:
		was := x.At.Bit
		x.At = rw.readMem(x.At)
		x.Size = rw.val(x.Size)
		x.At = keepBit(x.At, was, x.Size)
	case *ir.BitOrder:
		x.Left = rw.val(x.Left)
		x.Right = rw.val(x.Right)
	}

	if rw.value != nil {
		return rw.value(v)
	}

	return v
}

// keepBit is a bit field's place m after a rewrite, with the bit position
// it had before, was, put back if the rewrite made the position a
// constant that lies outside the place's storage. size is the field's
// size in bits.
//
// That happens to a program with a mistake in it:
//
//	DECLARE B(8) BIT(1);
//	I = 9;
//	B(I) = '1'B;
//
// Carrying the 9 forward makes the bit position the constant 8, the
// ninth bit of a variable that has eight. The program is wrong either
// way and stores outside B either way (/CHECK reports it when it runs).
// But a place whose position is a constant is held to be inside its
// storage (ir.Check), because for the compiler to make such a place is
// usually the compiler's mistake; so the position stays a value worked
// out when the program runs, as the program wrote it. simplify.go's mem
// does the same for a byte subscript.
func keepBit(m ir.Mem, was, size ir.Value) ir.Mem {
	now, isConst := m.Bit.(*ir.Const)
	if _, wasConst := was.(*ir.Const); !isConst || wasConst || was == nil {
		return m
	}

	// A place chosen by an index, reached through an address, or in
	// another frame has no storage to be outside of here.
	if m.Index != nil {
		return m
	}

	// The field's bytes: from the byte its first bit is in, as many as
	// its bits reach into (ir.Check's own reckoning).
	bytes := 0
	if n, ok := size.(*ir.Const); ok && now.Value >= 0 {
		bytes = int((now.Value%8 + n.Value + 7) / 8)
	}

	first := m.Offset + int(now.Value/8)

	if now.Value < 0 || !inStorage(m, first) && !(bytes == 0 && inStorage(m, first-1)) ||
		bytes > 0 && !inStorage(m, first+bytes-1) {
		m.Bit = was
	}

	return m
}

// positionOf rewrites the values a place's position depends on.
func (rw *rewriter) positionOf(m ir.Mem) ir.Mem {
	m.Index = rw.val(m.Index)
	m.Bit = rw.val(m.Bit)
	m.Frame = rw.val(m.Frame)

	return m
}

// readMem rewrites a place that is read: its position, then the place.
func (rw *rewriter) readMem(m ir.Mem) ir.Mem {
	m = rw.positionOf(m)

	if rw.mem != nil {
		m = rw.mem(m)
	}

	return m
}

// writeMem rewrites a place that is written: its position, and the place
// itself only if it is reached through an address.
func (rw *rewriter) writeMem(m ir.Mem) ir.Mem {
	m = rw.positionOf(m)

	if rw.stored != nil && !m.Deferred {
		return rw.stored(m)
	}

	if rw.mem != nil && (m.Deferred || rw.writes) {
		m = rw.mem(m)
	}

	return m
}

func (rw *rewriter) text(t ir.Text, write bool) ir.Text {
	if write {
		t.At = rw.writeMem(t.At)
	} else {
		t.At = rw.readMem(t.At)
	}

	// A string's length must stay a load of a place (ir.Check), so only
	// the place is rewritten, never the load itself.
	if load, ok := t.Len.(*ir.Load); ok {
		load.From = rw.readMem(load.From)
	} else {
		t.Len = rw.val(t.Len)
	}

	return t
}

func (rw *rewriter) packed(p ir.Packed, write bool) ir.Packed {
	if write {
		p.At = rw.writeMem(p.At)
	} else {
		p.At = rw.readMem(p.At)
	}

	return p
}

func (rw *rewriter) float(f ir.Floating, write bool) ir.Floating {
	if f.At == (ir.Mem{}) {
		return f
	}

	if write {
		f.At = rw.writeMem(f.At)
	} else {
		f.At = rw.readMem(f.At)
	}

	return f
}

// cond rewrites a condition.
func (rw *rewriter) cond(c ir.Cond) {
	switch c := c.(type) {
	case *ir.Cmp:
		if len(c.Before) > 0 && !rw.inner {
			return
		}

		rw.stmts(c.Before)
		c.Left = rw.val(c.Left)
		c.Right = rw.val(c.Right)
	case *ir.TextCmp:
		if len(c.Before) > 0 && !rw.inner {
			return
		}

		rw.stmts(c.Before)
		c.Left = rw.text(c.Left, false)
		c.Right = rw.text(c.Right, false)
	case *ir.DecimalCmp:
		if len(c.Before) > 0 && !rw.inner {
			return
		}

		rw.stmts(c.Before)
		c.Left = rw.packed(c.Left, false)
		c.Right = rw.packed(c.Right, false)
	case *ir.FloatCmp:
		if len(c.Before) > 0 && !rw.inner {
			return
		}

		rw.stmts(c.Before)
		c.Left = rw.float(c.Left, false)
		c.Right = rw.float(c.Right, false)
	case *ir.And:
		rw.cond(c.Left)
		rw.cond(c.Right)
	case *ir.Or:
		rw.cond(c.Left)
		rw.cond(c.Right)
	case *ir.Not:
		rw.cond(c.Of)
	}
}

func (rw *rewriter) stmts(list []ir.Stmt) {
	for _, st := range list {
		rw.stmt(st)
	}
}

// stmt rewrites what a statement reads.
func (rw *rewriter) stmt(st ir.Stmt) {
	switch s := st.(type) {
	case *ir.Assign:
		s.Value = rw.val(s.Value)
		s.To = rw.writeMem(s.To)
	case *ir.Move:
		s.From = rw.text(s.From, false)
		s.To = rw.text(s.To, true)
	case *ir.Fill:
		s.To = rw.writeMem(s.To)
	case *ir.Insert:
		was := s.To.Bit
		s.Value = rw.val(s.Value)
		s.Size = rw.val(s.Size)
		s.To = keepBit(rw.writeMem(s.To), was, s.Size)
	case *ir.Call:
		for i := range s.Args {
			s.Args[i] = rw.val(s.Args[i])
		}

		if s.Via != nil {
			via := rw.readMem(*s.Via)
			s.Via = &via
		}

		s.Link = rw.val(s.Link)

		if s.Result != nil {
			result := rw.writeMem(*s.Result)
			s.Result = &result
		}
	case *ir.Decimal:
		s.Left = rw.packed(s.Left, false)
		s.Right = rw.packed(s.Right, false)
		s.To = rw.packed(s.To, true)
	case *ir.Shift:
		s.From = rw.packed(s.From, false)
		s.To = rw.packed(s.To, true)
	case *ir.Float:
		s.Left = rw.float(s.Left, false)
		s.Right = rw.float(s.Right, false)
		s.To = rw.float(s.To, true)
	case *ir.FloatMove:
		s.From = rw.float(s.From, false)
		s.To = rw.float(s.To, true)
	case *ir.LongToPacked:
		s.From = rw.val(s.From)
		s.To = rw.packed(s.To, true)
	case *ir.PackedToLong:
		s.From = rw.packed(s.From, false)
		s.To = rw.writeMem(s.To)
	case *ir.LongToFloat:
		s.From = rw.val(s.From)
		s.To = rw.float(s.To, true)
	case *ir.FloatToLong:
		s.From = rw.float(s.From, false)
		s.To = rw.writeMem(s.To)
	case *ir.Power:
		s.Base = rw.float(s.Base, false)
		s.Real = rw.float(s.Real, false)
		s.Integer = rw.val(s.Integer)
		s.To = rw.float(s.To, true)
	case *ir.MathCall:
		for i := range s.Args {
			s.Args[i] = rw.float(s.Args[i], false)
		}

		if s.Long != nil {
			long := rw.readMem(*s.Long)
			s.Long = &long
		}

		s.To = rw.float(s.To, true)
	case *ir.When:
		if !rw.inner {
			return
		}

		rw.cond(s.If)
		rw.stmts(s.Then)
		rw.stmts(s.Else)
	case *ir.SetLabel:
		s.Frame = rw.val(s.Frame)
		s.To = rw.writeMem(s.To)
	case *ir.SetEntry:
		s.Link = rw.val(s.Link)
		s.To = rw.writeMem(s.To)
	case *ir.SaveSP:
		s.To = rw.writeMem(s.To)
	case *ir.RestoreSP:
		s.From = rw.readMem(s.From)
	case *ir.StackAlloc:
		s.Size = rw.val(s.Size)
		s.To = rw.writeMem(s.To)
	}
}

// term rewrites what a terminator reads.
func (rw *rewriter) term(t ir.Terminator) {
	switch t := t.(type) {
	case *ir.Branch:
		rw.cond(t.If)
	case *ir.Return:
		t.Status = rw.val(t.Status)

		if t.Result != nil {
			result := rw.readMem(*t.Result)
			t.Result = &result
		}
	case *ir.Switch:
		t.Index = rw.val(t.Index)
	case *ir.JumpVia:
		t.At = rw.readMem(t.At)
	}
}

// eachRead calls f on every Load and every place reached through an
// address in a statement, terminator, or block, inner statements
// included: a walk that changes nothing, for counting uses.
func eachRead(f func(ir.Value, *ir.Mem)) *rewriter {
	return &rewriter{
		inner: true,
		value: func(v ir.Value) ir.Value {
			f(v, nil)

			return v
		},
		mem: func(m ir.Mem) ir.Mem {
			f(nil, &m)

			return m
		},
	}
}
