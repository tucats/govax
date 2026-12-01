package ir

// CloneValue is a copy of a value tree that shares no node with it, so
// that a pass may put the copy in another statement and later change
// either in place.
func CloneValue(v Value) Value {
	switch v := v.(type) {
	case nil:
		return nil
	case *Register:
		c := *v

		return &c
	case *Arg:
		c := *v

		return &c
	case *Const:
		c := *v

		return &c
	case *Load:
		return &Load{From: CloneMem(v.From), W: v.W}
	case *Addr:
		return &Addr{Of: CloneMem(v.Of)}
	case *CodeAddr:
		c := *v

		return &c
	case *GlobalAddr:
		c := *v

		return &c
	case *Op:
		return &Op{Kind: v.Kind, Left: CloneValue(v.Left), Right: CloneValue(v.Right)}
	case *Wide:
		return &Wide{Kind: v.Kind, Left: CloneValue(v.Left), Right: CloneValue(v.Right), Shift: v.Shift}
	case *Field:
		return &Field{At: CloneMem(v.At), Size: CloneValue(v.Size), Signed: v.Signed}
	case *BitOrder:
		return &BitOrder{Left: CloneValue(v.Left), Right: CloneValue(v.Right)}
	case *Convert:
		return &Convert{To: v.To, From: CloneValue(v.From)}
	case *Symbolic:
		c := *v

		return &c
	}

	panic("ir: CloneValue of an unknown value")
}

// CloneMem is a copy of a place whose values (its index, bit offset, and
// frame) are copies; the slot, datum, or static it names is the same.
func CloneMem(m Mem) Mem {
	m.Index = CloneValue(m.Index)
	m.Bit = CloneValue(m.Bit)
	m.Frame = CloneValue(m.Frame)

	return m
}

// CloneCond is a copy of a condition, if it is one of longword
// comparisons (and And, Or, and Not of them) with no statements of its
// own; false for any other, which a pass then leaves where it is.
func CloneCond(c Cond) (Cond, bool) {
	switch c := c.(type) {
	case *Cmp:
		if len(c.Before) > 0 {
			return nil, false
		}

		return &Cmp{Rel: c.Rel, Left: CloneValue(c.Left), Right: CloneValue(c.Right)}, true
	case *And:
		l, okL := CloneCond(c.Left)
		r, okR := CloneCond(c.Right)

		return &And{Left: l, Right: r}, okL && okR
	case *Or:
		l, okL := CloneCond(c.Left)
		r, okR := CloneCond(c.Right)

		return &Or{Left: l, Right: r}, okL && okR
	case *Not:
		o, ok := CloneCond(c.Of)

		return &Not{Of: o}, ok
	}

	return nil, false
}
