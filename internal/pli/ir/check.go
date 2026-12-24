package ir

import (
	"fmt"

	"github.com/tucats/govax/internal/vaxfloat"
)

// Check verifies a routine's shape, the rules every later pass relies on:
// every block in the layout ends with a terminator whose targets are in
// the layout; every slot lies within the frame, slots don't overlap, and
// the frame is a whole number of longwords; every place is a slot or datum
// of the routine, and what is stored or moved there fits in it; every
// value's operands have the widths their operation takes. It returns the
// first problem found, or nil.
func Check(r *Routine) error {
	c := &checker{r: r, blocks: map[*Block]bool{}, slots: map[*Slot]bool{}, data: map[*Datum]bool{}}

	return c.check()
}

// checker checks one routine.
type checker struct {
	r      *Routine
	blocks map[*Block]bool
	slots  map[*Slot]bool
	data   map[*Datum]bool
}

func (c *checker) check() error {
	r := c.r

	if r.FrameSize%4 != 0 || r.FrameSize < 0 {
		return fmt.Errorf("%s: frame of %d bytes", r.Name, r.FrameSize)
	}

	if len(r.Blocks) == 0 {
		return fmt.Errorf("%s: no blocks", r.Name)
	}

	used := map[int]*Slot{}

	for _, s := range r.Slots {
		if s.Offset >= 0 || s.Size < 0 || -s.Offset > r.FrameSize || s.Offset+s.Size > 0 {
			return fmt.Errorf("%s: slot %s at %d, %d bytes, outside the frame of %d", r.Name, s.Name, s.Offset, s.Size, r.FrameSize)
		}

		for b := s.Offset; b < s.Offset+s.Size; b++ {
			if other := used[b]; other != nil {
				return fmt.Errorf("%s: slots %s and %s overlap", r.Name, other.Name, s.Name)
			}

			used[b] = s
		}

		c.slots[s] = true
	}

	for _, d := range r.Data {
		c.data[d] = true
	}

	for _, d := range r.Data {
		if d.Kind == DescriptorDatum && d.Descriptor.Points != nil && !c.data[d.Descriptor.Points] {
			return fmt.Errorf("%s: %s points at a datum not in the routine", r.Name, d.Name)
		}
	}

	for _, b := range r.Blocks {
		if c.blocks[b] {
			return fmt.Errorf("%s: block %s twice in the layout", r.Name, b.Name)
		}

		c.blocks[b] = true
	}

	for _, b := range r.Blocks {
		if err := c.block(b); err != nil {
			return fmt.Errorf("%s: %s: %w", r.Name, b.Name, err)
		}
	}

	return nil
}

// block checks a block's statements and terminator.
func (c *checker) block(b *Block) error {
	for _, s := range b.Stmts {
		if err := c.stmt(s); err != nil {
			return fmt.Errorf("%s: %w", Statement(s), err)
		}
	}

	switch t := b.End.(type) {
	case nil:
		return fmt.Errorf("no terminator")
	case *Jump:
		return c.target(t.To)
	case *Branch:
		if err := c.cond(t.If); err != nil {
			return err
		}

		if err := c.target(t.Then); err != nil {
			return err
		}

		return c.target(t.Else)
	case *Return:
		if t.Result != nil {
			return c.place(*t.Result, 8)
		}

		return c.value(t.Status, Long)
	case *Switch:
		for _, b := range append(append([]*Block(nil), t.Targets...), t.Default) {
			if err := c.target(b); err != nil {
				return err
			}
		}

		return c.value(t.Index, Long)
	case *JumpVia:
		return c.place(t.At, 8)
	}

	return nil
}

// target checks that a jump's target is in the layout.
func (c *checker) target(b *Block) error {
	if b == nil || !c.blocks[b] {
		return fmt.Errorf("a jump to a block not in the layout")
	}

	return nil
}

// stmt checks a statement.
func (c *checker) stmt(s Stmt) error {
	switch s := s.(type) {
	case *Assign:
		if s.To.Datum != nil {
			return fmt.Errorf("a store into constant data")
		}

		if err := c.place(s.To, int(s.Value.Width())); err != nil {
			return err
		}

		return c.value(s.Value, s.Value.Width())
	case *Move:
		if s.To.At.Datum != nil {
			return fmt.Errorf("a move into constant data")
		}

		return c.texts(s.To, s.From)
	case *Fill:
		if s.To.Datum != nil || s.To.Index != nil || s.Length <= 0 || s.Length > 65535 {
			return fmt.Errorf("a fill of %d bytes at a place it can't be", s.Length)
		}

		return c.place(s.To, s.Length)
	case *Decimal:
		if s.Kind == Neg {
			return fmt.Errorf("a packed negation")
		}

		return c.packed(true, s.To, s.Left, s.Right)
	case *Shift:
		if s.Count < -MaxDigits || s.Count > MaxDigits {
			return fmt.Errorf("a shift of %d digits", s.Count)
		}

		return c.packed(true, s.To, s.From)
	case *Float:
		if s.Kind == Neg {
			if s.Right != (Floating{}) {
				return fmt.Errorf("a floating negation with two operands")
			}

			return c.floating(s.To.Format, true, s.To, s.Left)
		}

		if s.Kind != Add && s.Kind != Sub && s.Kind != Mul && s.Kind != Div {
			return fmt.Errorf("a floating %s", s.Kind)
		}

		return c.floating(s.To.Format, true, s.To, s.Left, s.Right)
	case *FloatMove:
		if dg(s.To.Format, s.From.Format) {
			return fmt.Errorf("a conversion between D and G, which the VAX has no instruction for")
		}

		if err := c.floating(s.To.Format, true, s.To); err != nil {
			return err
		}

		return c.floating(s.From.Format, false, s.From)
	case *LongToPacked:
		if err := c.packed(true, s.To); err != nil {
			return err
		}

		return c.value(s.From, Long)
	case *PackedToLong:
		if s.To.Datum != nil {
			return fmt.Errorf("a store into constant data")
		}

		if err := c.place(s.To, int(Long)); err != nil {
			return err
		}

		return c.packed(false, s.From)
	case *LongToFloat:
		if err := c.floating(s.To.Format, true, s.To); err != nil {
			return err
		}

		return c.value(s.From, Long)
	case *FloatToLong:
		if s.To.Datum != nil {
			return fmt.Errorf("a store into constant data")
		}

		if err := c.place(s.To, int(Long)); err != nil {
			return err
		}

		return c.floating(s.From.Format, false, s.From)
	case *Power:
		f := s.Base.Format

		switch {
		case s.Routine == "":
			return fmt.Errorf("a power by no routine")
		case s.To.At.Index != nil:
			return fmt.Errorf("a power into an indexed place")
		case s.Integer == nil && s.Real.Format != f:
			return fmt.Errorf("a power of %s to %s", f, s.Real.Format)
		case s.Integer != nil:
			if err := c.value(s.Integer, Long); err != nil {
				return err
			}
		default:
			if err := c.floating(f, false, s.Real); err != nil {
				return err
			}
		}

		if err := c.floating(f, true, s.To); err != nil {
			return err
		}

		return c.floating(f, false, s.Base)
	case *MathCall:
		switch {
		case s.Routine == "":
			return fmt.Errorf("a call of no routine")
		case s.To.At.Index != nil:
			return fmt.Errorf("a call's result into an indexed place")
		}

		if err := c.floating(s.To.Format, true, s.To); err != nil {
			return err
		}

		return c.floating(s.To.Format, false, s.Args...)
	case *When:
		if err := c.cond(s.If); err != nil {
			return err
		}

		for _, list := range [][]Stmt{s.Then, s.Else} {
			for _, x := range list {
				if err := c.stmt(x); err != nil {
					return err
				}
			}
		}
	case *Insert:
		if s.To.Datum != nil {
			return fmt.Errorf("an insert into constant data")
		}

		if err := c.field(s.To, s.Size); err != nil {
			return err
		}

		return c.value(s.Value, Long)
	case *SaveSP:
		return c.place(s.To, 4)
	case *SetHandler:
		if s.Routine == "" {
			return fmt.Errorf("a condition handler with no name")
		}
	case *SetLabel:
		if s.Routine != nil {
			if !s.Block.Exported || s.Frame == nil {
				return fmt.Errorf("a LABEL value of %s's block %s, not exported or with no frame", s.Routine.Name, s.Block.Name)
			}
		} else if err := c.target(s.Block); err != nil {
			return err
		}

		return c.place(s.To, 8)
	case *SetEntry:
		if s.Routine == "" {
			return fmt.Errorf("an ENTRY value of no routine")
		}

		if s.Link != nil {
			if err := c.value(s.Link, Long); err != nil {
				return err
			}
		}

		return c.place(s.To, 8)
	case *RestoreSP:
		return c.place(s.From, 4)
	case *StackAlloc:
		if err := c.place(s.To, 4); err != nil {
			return err
		}

		return c.value(s.Size, Long)
	case *Call:
		if (s.Routine == "") == (s.Via == nil) {
			return fmt.Errorf("a call of no routine, or of a routine and an ENTRY value")
		}

		if s.Via != nil {
			if err := c.place(*s.Via, 8); err != nil {
				return err
			}
		}

		if s.Result != nil {
			if s.Result.Index != nil || s.Result.Datum != nil {
				return fmt.Errorf("a function's value stored at %s", mem(*s.Result))
			}

			size := 4
			if s.Quad {
				size = 8
			}

			if err := c.place(*s.Result, size); err != nil {
				return err
			}
		}

		for _, a := range s.Args {
			if err := c.value(a, Long); err != nil {
				return err
			}
		}
	}

	return nil
}

// MaxDigits is the most digits a packed decimal operand has, the VAX's
// limit.
const MaxDigits = 31

// packed checks packed decimal operands: each of 1 to 31 digits, its bytes
// within its place; the first not constant data if it is stored into.
func (c *checker) packed(stored bool, ps ...Packed) error {
	for i, p := range ps {
		if p.Digits < 1 || p.Digits > MaxDigits {
			return fmt.Errorf("%s has %d digits", mem(p.At), p.Digits)
		}

		if i == 0 && stored && p.At.Datum != nil {
			return fmt.Errorf("a store into constant data")
		}

		if err := c.place(p.At, p.Digits/2+1); err != nil {
			return err
		}
	}

	return nil
}

// floating checks floating operands, each of format f, its bytes within its
// place; the first not constant data if it is stored into.
func (c *checker) floating(f vaxfloat.Format, stored bool, fs ...Floating) error {
	for i, x := range fs {
		if x.Format != f {
			return fmt.Errorf("%s is %s, in an operation in %s", mem(x.At), x.Format, f)
		}

		if i == 0 && stored && x.At.Datum != nil {
			return fmt.Errorf("a store into constant data")
		}

		if err := c.place(x.At, f.Size()); err != nil {
			return err
		}
	}

	return nil
}

// dg reports whether two formats are D and G, either way round.
func dg(a, b vaxfloat.Format) bool {
	return a == vaxfloat.D && b == vaxfloat.G || a == vaxfloat.G && b == vaxfloat.D
}

// place checks that n bytes at m are within its slot, datum, or static.
func (c *checker) place(m Mem, n int) error {
	var size int

	if m.Bit != nil {
		return fmt.Errorf("%s has a bit offset, where bytes are read or written", mem(m))
	}

	// A place in another activation's frame is a slot of an outer
	// routine, its frame a longword value.
	if m.Frame != nil {
		if m.Slot == nil || m.Slot.Routine == nil {
			return fmt.Errorf("%s is in another frame but no routine's slot", mem(m))
		}

		if m.Index != nil {
			if err := c.value(m.Index, Long); err != nil {
				return err
			}
		}

		return c.value(m.Frame, Long)
	}

	// A place reached through an address has its room checked where the
	// room was made (StackAlloc); the address is a longword slot's.
	if m.Deferred {
		if m.Slot == nil || !c.own(m.Slot) {
			return fmt.Errorf("%s isn't reached through one of the routine's slots", mem(m))
		}

		if m.Index != nil {
			return c.value(m.Index, Long)
		}

		return nil
	}

	switch {
	case m.Static != nil && m.Slot == nil && m.Datum == nil:
		size = m.Static.Size
	case m.Slot != nil && m.Datum == nil && m.Static == nil:
		if !c.own(m.Slot) {
			return fmt.Errorf("slot %s isn't the routine's", m.Slot.Name)
		}

		size = m.Slot.Size
	case m.Datum != nil && m.Slot == nil && m.Static == nil:
		if !c.data[m.Datum] {
			return fmt.Errorf("datum %s isn't the routine's", m.Datum.Name)
		}

		size = m.Datum.Size()
	default:
		return fmt.Errorf("a place that is not one slot, datum, or static")
	}

	// An indexed place's element is chosen when the program runs, so only
	// its index can be checked: a longword, by a positive scale.
	if m.Index != nil {
		if m.Scale <= 0 {
			return fmt.Errorf("%s is indexed by a scale of %d", mem(m), m.Scale)
		}

		return c.value(m.Index, Long)
	}

	if m.Offset < 0 || m.Offset+n > size {
		return fmt.Errorf("%d bytes at %s, which has %d", n, mem(m), size)
	}

	return nil
}

// texts checks character strings: each place with room for its longest,
// and a length known only when the program runs a word or longword loaded
// from a place without an index (Text's rule).
func (c *checker) texts(ts ...Text) error {
	for _, t := range ts {
		// A string whose length is known only when the program runs has
		// Length as the most it can be, which needn't fit where this one
		// starts: SUBSTR(S, 24) of a 30-character S is at most 30 long by
		// its type and 7 by its place. Only its start is checked. (As
		// lowered, such a place has an index, which isn't checked at all;
		// /OPTIMIZE's simplify pass makes the index of a known subscript
		// part of the offset.)
		room := t.Length
		if t.Len != nil {
			room = 0
		}

		if err := c.place(t.At, room); err != nil {
			return err
		}

		if t.Len == nil {
			continue
		}

		load, ok := t.Len.(*Load)
		if !ok || load.From.Index != nil || load.W == Byte {
			return fmt.Errorf("a string's length %s isn't a word or longword at a place", value(t.Len))
		}

		if err := c.place(load.From, int(load.W)); err != nil {
			return err
		}
	}

	return nil
}

// value checks a value tree, which must be of width w.
func (c *checker) value(v Value, w Width) error {
	if v == nil {
		return fmt.Errorf("a missing value")
	}

	if v.Width() != w {
		return fmt.Errorf("%s is .%s where .%s is needed", value(v), widthNames[v.Width()], widthNames[w])
	}

	switch v := v.(type) {
	case *Arg:
		if v.N < 1 || v.N > 255 {
			return fmt.Errorf("argument %d of the argument list", v.N)
		}
	case *Register:
		if v.N != R1 && v.N != AP && v.N != FP {
			return fmt.Errorf("register %d's value", v.N)
		}
	case *Const:
		bits := uint(8 * v.W)
		if limit := int64(1) << (bits - 1); v.Value < -limit || v.Value >= limit {
			return fmt.Errorf("%d doesn't fit in .%s", v.Value, widthNames[v.W])
		}
	case *Load:
		return c.place(v.From, int(v.W))
	case *Symbolic:
		if v.Name == "" {
			return fmt.Errorf("a symbol's value with no name")
		}
	case *Addr:
		return c.place(v.Of, 0)
	case *CodeAddr:
		if !v.Block.Exported {
			return fmt.Errorf("the address of %s's block %s, not exported", v.Routine.Name, v.Block.Name)
		}
	case *GlobalAddr:
		if v.Name == "" {
			return fmt.Errorf("a global symbol's address with no name")
		}
	case *Op:
		if err := c.value(v.Left, Long); err != nil {
			return err
		}

		if (v.Kind == Neg) != (v.Right == nil) {
			return fmt.Errorf("%s with the wrong number of operands", v.Kind)
		}

		// An Ash's count may be computed (IBM's ISLL, ISRL, RAISE2):
		// ASHL reads the low byte of whatever longword it is given.

		if v.Right != nil {
			return c.value(v.Right, Long)
		}
	case *Wide:
		limit := 31
		if v.Kind == WideDiv {
			limit = 63
		}

		if v.Shift < 1 || v.Shift > limit {
			return fmt.Errorf("%s by %d bits", v.Kind, v.Shift)
		}

		if err := c.value(v.Left, Long); err != nil {
			return err
		}

		return c.value(v.Right, Long)
	case *Convert:
		if v.From.Width() == v.To {
			return fmt.Errorf("a conversion to the same width")
		}

		return c.value(v.From, v.From.Width())
	case *Field:
		return c.field(v.At, v.Size)
	case *BitOrder:
		if err := c.value(v.Left, Long); err != nil {
			return err
		}

		return c.value(v.Right, Long)
	}

	return nil
}

// field checks a bit field: a size from 0 to 32, a constant or a longword,
// and when its first bit and size are constants, its bytes within its
// place. A Bit the program computes is only checked to be a longword.
func (c *checker) field(m Mem, size Value) error {
	if err := c.value(size, Long); err != nil {
		return err
	}

	n, constSize := size.(*Const)
	if constSize && (n.Value < 0 || n.Value > 32) {
		return fmt.Errorf("a field of %d bits", n.Value)
	}

	at := byteOf(m)

	switch b := m.Bit.(type) {
	case nil:
	case *Const:
		if b.Value < 0 {
			return fmt.Errorf("%s starts %d bits before its place", mem(m), -b.Value)
		}

		at.Offset += int(b.Value / 8)

		if constSize {
			return c.place(at, int((b.Value%8+n.Value+7)/8))
		}
	default:
		if err := c.value(b, Long); err != nil {
			return err
		}

		return c.place(at, 0)
	}

	if constSize {
		return c.place(at, int((n.Value+7)/8))
	}

	return c.place(at, 0)
}

// cond checks a condition tree.
func (c *checker) cond(x Cond) error {
	switch x := x.(type) {
	case *Cmp:
		for _, s := range x.Before {
			if err := c.stmt(s); err != nil {
				return err
			}
		}

		if err := c.value(x.Left, Long); err != nil {
			return err
		}

		return c.value(x.Right, Long)
	case *TextCmp:
		for _, s := range x.Before {
			if err := c.stmt(s); err != nil {
				return err
			}
		}

		return c.texts(x.Left, x.Right)
	case *DecimalCmp:
		for _, s := range x.Before {
			if err := c.stmt(s); err != nil {
				return err
			}
		}

		return c.packed(false, x.Left, x.Right)
	case *FloatCmp:
		for _, s := range x.Before {
			if err := c.stmt(s); err != nil {
				return err
			}
		}

		return c.floating(x.Left.Format, false, x.Left, x.Right)
	case *And:
		if err := c.cond(x.Left); err != nil {
			return err
		}

		return c.cond(x.Right)
	case *Or:
		if err := c.cond(x.Left); err != nil {
			return err
		}

		return c.cond(x.Right)
	case *Not:
		return c.cond(x.Of)
	case nil:
		return fmt.Errorf("a missing condition")
	}

	return nil
}

// own reports whether a slot is the routine's: one of its Slots, a
// longword of its argument list (Slot.Arg), or a register cell
// (Slot.InRegister).
func (c *checker) own(s *Slot) bool {
	return c.slots[s] || ((s.Arg > 0 || s.InRegister) && s.Routine == c.r)
}
