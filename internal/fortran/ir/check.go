package ir

import (
	"fmt"
	"sort"
)

// Check verifies what the code generator relies on in a routine: every
// block ends with a terminator, every jump and branch goes to one of the
// routine's blocks, the blocks' names are unique, every cell and datum a
// statement uses is the routine's, and the cells lie in $LOCAL one after
// another, overlapping only where EQUIVALENCE made them. It returns the
// first problem found, or nil. Lowering's tests run it on every routine.
//
// A checker like this is a compiler writer's safety net. Each pass assumes
// the IR it's given obeys certain rules (its invariants), and a pass with a
// bug may quietly break one; the damage would then show up much later, as
// wrong VAX code, far from its cause. Running Check after lowering and after
// each optimizer pass (opt.Optimize does) catches the break at the pass that
// made it. Its errors are for the compiler's authors, not its users: a
// FORTRAN program can't cause one.
func Check(r *Routine) error {
	// Sets (maps to true) of what belongs to the routine, so that each
	// reference below can be checked with one lookup.
	blocks := map[*Block]bool{}
	names := map[string]bool{}

	for _, b := range r.Blocks {
		if names[b.Name] {
			return fmt.Errorf("%s: two blocks named %s", r.Name, b.Name)
		}

		blocks[b], names[b.Name] = true, true
	}

	cells := map[*Cell]bool{}

	var local, frame []*Cell

	for _, c := range r.Cells {
		cells[c] = true

		switch {
		case c.Common != nil || c.Register != 0:
		case c.Frame:
			frame = append(frame, c)
		default:
			local = append(local, c)
		}

		// A reentrant routine shares nothing of the compiler's between activations
		// but a FORMAT's parsed form.
		if r.Reentrant && c.Sym == nil && !c.Frame && c.Common == nil && c.Register == 0 &&
			c.Kind != FormatCell {
			return fmt.Errorf("%s: cell %s of a reentrant routine is in $LOCAL", r.Name, c.Name)
		}
	}

	if err := checkArea(r, local, "$LOCAL", r.LocalSize); err != nil {
		return err
	}

	if err := checkArea(r, frame, "the frame", r.FrameSize); err != nil {
		return err
	}

	data := map[*Datum]bool{}
	for _, d := range r.Data {
		data[d] = true
	}

	// An internal procedure uses its host's cells too, by their own names, and
	// a module procedure's internal procedure its host's host's, the module's.
	for h := r.Host; h != nil; h = h.Host {
		for _, c := range h.Cells {
			cells[c] = true
		}
	}

	for _, e := range r.Entries {
		if e.First != nil && !blocks[e.First] {
			return fmt.Errorf("%s: entry point %s starts at a block not laid out", r.Name, e.Name)
		}

		for _, a := range e.Args {
			if !cells[a.Param.Through] {
				return fmt.Errorf("%s: entry point %s's argument %s has no cell of the routine's", r.Name, e.Name, a.Param.Name)
			}
		}
	}

	for _, v := range r.VFEs {
		for _, b := range v.Cases {
			if !blocks[b] {
				return fmt.Errorf("%s: %s has an expression at a block not laid out", r.Name, v.Name)
			}
		}
	}

	c := checker{r: r, blocks: blocks, cells: cells, data: data}

	for _, b := range r.Blocks {
		if err := c.block(b); err != nil {
			return fmt.Errorf("%s: %s: %w", r.Name, b.Name, err)
		}
	}

	return nil
}

// checker is Check's state: what belongs to the routine.
type checker struct {
	r      *Routine
	blocks map[*Block]bool
	cells  map[*Cell]bool
	data   map[*Datum]bool
}

// block checks one block.
func (c *checker) block(b *Block) error {
	// First the block's statements, then its terminator. Each case sets err
	// rather than returning at once, so the common check after the switch
	// can stop at the first error.
	for _, s := range b.Stmts {
		var err error

		switch s := s.(type) {
		case *Assign:
			if err = c.mem(s.Dst); err == nil {
				// A character comparison or index may be the whole value
				// assigned.
				switch src := s.Src.(type) {
				case *CharCmp:
					err = c.charCompare(src)
				case *CharIndex:
					err = c.charIndex(src)
				default:
					err = c.expr(s.Src)
				}
			}

			if err == nil && s.Dst.T == Hexa {
				err = fmt.Errorf("%s moves a COMPLEX*32 value whole", StmtText(s))
			}

			if err == nil && s.Dst.T != s.Src.Type() {
				err = fmt.Errorf("%s assigns a %s value to a %s place", StmtText(s), s.Src.Type(), s.Dst.T)
			}

			if err == nil && s.InPlace && InPlaceOperand(s) == nil {
				err = fmt.Errorf("%s isn't an operation on its own place", StmtText(s))
			}

		case *CharMove:
			if err = c.text(s.Dst); err == nil {
				err = c.text(s.Src)
			}

			// Pieces are of a length known when compiling, the same for both
			// places, and short enough.
			if err == nil && s.Pieces {
				n, ok := s.Dst.Len.(*Const)
				m, same := s.Src.Len.(*Const)

				if !ok || !same || n.Int() != m.Int() || n.Int() < 1 || n.Int() > MaxPieces {
					err = fmt.Errorf("%s can't be moved in pieces", StmtText(s))
				}
			}

		case *Call:
			if s.Through != nil {
				err = c.mem(s.Through)
			}

			for _, a := range s.Args {
				if err != nil {
					break
				}

				if a.Routine != "" {
					if a.Ref != nil || a.Value != nil {
						err = fmt.Errorf("%s passes the routine %s and a value too", StmtText(s), a.Routine)
					}
				} else if a.Ref != nil {
					err = c.mem(a.Ref)
				} else if err = c.expr(a.Value); err == nil && a.Value.Type().Size() < 4 {
					// A value is pushed as one or more longwords.
					err = fmt.Errorf("%s passes a %s value, shorter than a longword", StmtText(s), a.Value.Type())
				}

				if err != nil {
					break
				}
			}

			if err == nil && s.Result != nil {
				err = c.mem(s.Result)
			}

		case *StackAllocate:
			if err = c.expr(s.Size); err == nil {
				err = c.mem(s.Dst)
			}

			if err == nil && (s.Size.Type() != Long || s.Dst.T != Long) {
				err = fmt.Errorf("%s isn't of Longs", StmtText(s))
			}

		case *StackRelease:
			if err = c.expr(s.To); err == nil && s.To.Type() != Long {
				err = fmt.Errorf("%s isn't of a Long", StmtText(s))
			}

		case *StackMark:
			if err = c.mem(s.Dst); err == nil && s.Dst.T != Long {
				err = fmt.Errorf("%s isn't of a Long", StmtText(s))
			}
		}

		if err != nil {
			return err
		}
	}

	switch t := b.End.(type) {
	case nil:
		return fmt.Errorf("no terminator")
	case *Jump:
		return c.target(t.To)
	case *Branch:
		if err := c.target(t.True); err != nil {
			return err
		}

		if err := c.target(t.False); err != nil {
			return err
		}

		return c.condition(t.Cond)
	case *Switch:
		if t.Index.Type() != Long {
			return fmt.Errorf("a switch on a %s", t.Index.Type())
		}

		if err := c.targets(append([]*Block{t.Else}, t.Targets...)); err != nil {
			return err
		}

		return c.expr(t.Index)
	case *Sign:
		if err := c.targets([]*Block{t.Neg, t.Zero, t.Pos}); err != nil {
			return err
		}

		return c.expr(t.Value)
	case *IndirectJump:
		if t.Through.T != Long {
			return fmt.Errorf("a jump through a %s", t.Through.T)
		}

		if err := c.targets(t.Targets); err != nil {
			return err
		}

		return c.mem(t.Through)
	case *Return:
		if t.Value != nil {
			return c.expr(t.Value)
		}
	}

	return nil
}

// targets checks each of a terminator's targets.
func (c *checker) targets(list []*Block) error {
	for _, b := range list {
		if err := c.target(b); err != nil {
			return err
		}
	}

	return nil
}

// target checks that a jump's or branch's target is the routine's.
func (c *checker) target(b *Block) error {
	if !c.blocks[b] {
		return fmt.Errorf("a jump to a block not laid out")
	}

	return nil
}

// mem checks that a place's base is the routine's.
func (c *checker) mem(m *Mem) error {
	switch {
	case m.Cell != nil && !c.cells[m.Cell]:
		return fmt.Errorf("cell %s isn't the routine's", m.Cell.Name)
	case m.Datum != nil && !c.data[m.Datum]:
		return fmt.Errorf("datum %s isn't the routine's", m.Datum.Name)
	case m.Cell == nil && m.Datum == nil && m.Param == nil && m.Ptr == nil:
		return fmt.Errorf("a place with no base")
	}

	if m.Ptr != nil {
		if m.Ptr.Type() != Long {
			return fmt.Errorf("an address of type %s", m.Ptr.Type())
		}

		if err := c.expr(m.Ptr); err != nil {
			return err
		}
	}

	if m.Index != nil {
		if m.Index.Type() != Long {
			return fmt.Errorf("an index of type %s", m.Index.Type())
		}

		return c.expr(m.Index)
	}

	return nil
}

// condition checks a Branch's condition: an expression, in which a
// character comparison may be an operand of And, Or, and Not, which the
// code generator branches on as it goes.
func (c *checker) condition(e Expr) error {
	switch e := e.(type) {
	case *CharCmp:
		return c.charCompare(e)

	case *Op:
		switch e.Op {
		case Not:
			return c.condition(e.X)
		case And, Or:
			if err := c.condition(e.X); err != nil {
				return err
			}

			return c.condition(e.Y)
		}
	}

	return c.expr(e)
}

// charCompare checks a character comparison's two places.
func (c *checker) charCompare(e *CharCmp) error {
	if err := c.text(e.X); err != nil {
		return err
	}

	return c.text(e.Y)
}

// charIndex checks a character index's two places, and that its base holds
// no register across MATCHC: a constant, or a load of a temporary.
func (c *checker) charIndex(e *CharIndex) error {
	if err := c.charCompare(&CharCmp{X: e.X, Y: e.Y}); err != nil {
		return err
	}

	switch b := e.Base.(type) {
	case *Const:
	case *Load:
		if b.Mem.Cell == nil || b.Mem.Cell.Kind != TempCell || b.Mem.Index != nil {
			return fmt.Errorf("%s has a base that isn't a temporary", ExprText(e))
		}
	default:
		return fmt.Errorf("%s has a base that must be computed", ExprText(e))
	}

	return c.expr(e.Base)
}

// text checks a CHARACTER value's place: a Byte place and a Long length.
func (c *checker) text(t Text) error {
	if t.Mem.T != Byte {
		return fmt.Errorf("a character value in a %s place", t.Mem.T)
	}

	if t.Len.Type() != Long {
		return fmt.Errorf("a character value's length of type %s", t.Len.Type())
	}

	if err := c.mem(t.Mem); err != nil {
		return err
	}

	return c.expr(t.Len)
}

// expr checks an expression's places and operand types.
func (c *checker) expr(e Expr) error {
	switch e := e.(type) {
	case *Load:
		if e.Mem.T == Hexa {
			return fmt.Errorf("%s loads a COMPLEX*32 value whole", ExprText(e))
		}

		return c.mem(e.Mem)

	case *Addr:
		return c.mem(e.Mem)

	case *LabelAddr:
		return c.target(e.Block)

	case *RoutineAddr, *FramePointer:
		return nil

	case *Op:
		if err := c.expr(e.X); err != nil {
			return err
		}

		if e.Op != Cvt && e.Op != Zext && e.Op != Round && e.Op != Low && e.X.Type() != e.T {
			return fmt.Errorf("%s has a %s operand", ExprText(e), e.X.Type())
		}

		if e.Y != nil {
			if err := c.expr(e.Y); err != nil {
				return err
			}

			if e.Y.Type() != e.T {
				return fmt.Errorf("%s has a %s operand", ExprText(e), e.Y.Type())
			}
		}

	case *Cmp:
		if err := c.expr(e.X); err != nil {
			return err
		}

		if err := c.expr(e.Y); err != nil {
			return err
		}

		if e.X.Type() != e.Y.Type() {
			return fmt.Errorf("%s compares a %s with a %s", ExprText(e), e.X.Type(), e.Y.Type())
		}

	case *Field:
		for _, x := range []Expr{e.X, e.Pos, e.Size} {
			if err := c.expr(x); err != nil {
				return err
			}

			if x.Type() != Long {
				return fmt.Errorf("%s has a %s operand", ExprText(e), x.Type())
			}
		}

	case *Guard:
		if e.Routine == "" {
			return fmt.Errorf("%s calls no routine", ExprText(e))
		}

		for _, x := range e.Operands() {
			if err := c.expr(x); err != nil {
				return err
			}

			if x.Type() != Long {
				return fmt.Errorf("%s has a %s operand", ExprText(e), x.Type())
			}
		}

	case *InRange:
		for _, x := range []Expr{e.X, e.Low, e.High} {
			if err := c.expr(x); err != nil {
				return err
			}

			if x.Type() != Long {
				return fmt.Errorf("%s has a %s operand", ExprText(e), x.Type())
			}
		}

	case *CharCmp:
		// The VAX's string instructions (CMPC3, CMPC5, MATCHC, MOVC3, ...)
		// use R0 to R5 for their own counts and addresses, and leave them
		// changed. A value the code generator was holding in one of those
		// registers would be lost, so these must stand where no register
		// holds anything: as a whole statement, or a branch's condition.
		return fmt.Errorf("%s is inside an expression, where it would hold registers across CMPC", ExprText(e))

	case *CharIndex:
		return fmt.Errorf("%s is inside an expression, where it would hold registers across MATCHC", ExprText(e))
	}

	return nil
}

// checkArea reports cells of one storage area, $LOCAL or the frame, that overlap but
// for EQUIVALENCE, or that are outside its size bytes.
func checkArea(r *Routine, cells []*Cell, area string, size int) error {
	sort.SliceStable(cells, func(i, j int) bool { return cells[i].Offset < cells[j].Offset })

	end := 0

	for _, c := range cells {
		if c.Offset < 0 {
			return fmt.Errorf("%s: cell %s at %d is outside %s", r.Name, c.Name, c.Offset, area)
		}

		if c.Offset < end && (c.Sym == nil || !c.Sym.Equivalenced) {
			return fmt.Errorf("%s: cell %s at %d overlaps the cell before it", r.Name, c.Name, c.Offset)
		}

		end = max(end, c.Offset+c.Size)
	}

	if end > size {
		return fmt.Errorf("%s: the cells end at %d, past %s's %d bytes", r.Name, end, area, size)
	}

	return nil
}
