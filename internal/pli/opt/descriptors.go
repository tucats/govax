package opt

import (
	"slices"
	"strings"

	"github.com/tucats/govax/internal/pli/ir"
)

// Descriptors: what a descriptor holds at each call.
//
// # Why
//
// PLIGRTL, the run-time library, is given most things by descriptor: a
// small block in the frame that says what a value is (its type, its
// length) and where it is (its address). Lowering builds one just before
// the call that takes it:
//
//	PUT SKIP LIST(COUNT);
//
//	move   $D1(12) = $K3(12)       the prototype: "a FIXED BINARY(31)"
//	assign $D1+4 = addr(COUNT)     and where this one is
//	call   PLIG$IO_PUT(addr($T1), addr($D1))
//
// So PLIGRTL has COUNT's address, and the optimizer must know which
// calls can use it: at those calls COUNT must be in its frame slot, not
// only in a register, and after one that may store through the address,
// the register is out of date.
//
// Lowering uses few descriptor slots, and one slot serves statement
// after statement: $D1 describes COUNT here, a string's characters
// there, a conversion's target somewhere else. Asking "which slots is
// $D1 ever given the address of?" (Summary.described) gives every one of
// them at every call that takes $D1, and so says that a conversion in a
// loop touches a variable that was only printed once, a page away.
//
// This file answers the question for one call at a time, from the
// statements of the call's own block: after the prototype is moved in,
// the descriptor holds exactly the addresses assigned into it since.
// Where the block doesn't show the descriptor being built from its
// prototype (lowering split the building over two blocks, say), nothing
// is said, and the caller falls back on every slot the descriptor is
// ever given.
//
// # What isn't followed
//
// PLIGRTL is trusted not to change the descriptors themselves in a way
// that matters here: it stores through the address a descriptor holds,
// not into the descriptor, and never makes one point at a variable of
// the program's that the program didn't give it. A descriptor given to
// any other routine, or changed by any other statement, is no longer
// known.

// descriptorsHeld finds, for each call statement of block b and each
// descriptor slot among its arguments, the slots whose addresses the
// descriptor holds at that call. A call or a descriptor with no entry
// isn't known (the file's comment); an entry with no slots is a
// descriptor known to hold the address of nothing in a frame (a
// constant's, a STATIC variable's, a parameter's argument).
func descriptorsHeld(b *ir.Block) map[*ir.Call]map[*ir.Slot][]*ir.Slot {
	var held map[*ir.Call]map[*ir.Slot][]*ir.Slot

	for call, descriptors := range descriptorsBuilt(b) {
		if held == nil {
			held = map[*ir.Call]map[*ir.Slot][]*ir.Slot{}
		}

		held[call] = map[*ir.Slot][]*ir.Slot{}

		for d, x := range descriptors {
			slots := []*ir.Slot{}

			for _, m := range x.places {
				if m.Slot != nil && !m.Deferred {
					slots = append(slots, m.Slot)
				}
			}

			held[call][d] = slots
		}
	}

	return held
}

// built is a descriptor as a block's statements have built it by the
// time of a call: the prototype moved in, the places whose addresses
// were assigned into it since, whether anything else was (a length, a
// count), and the statements that did all that.
type built struct {
	proto  *ir.Datum
	places []ir.Mem
	other  bool
	stmts  []ir.Stmt
}

// descriptorsBuilt finds, for each call statement of block b and each
// descriptor slot among its arguments, how the block's statements built
// the descriptor, where they show it (the file's comment).
func descriptorsBuilt(b *ir.Block) map[*ir.Call]map[*ir.Slot]built {
	var at map[*ir.Call]map[*ir.Slot]built

	// now is each descriptor slot the block has shown being built.
	now := map[*ir.Slot]built{}

	isDescriptor := func(m ir.Mem) bool {
		return m.Slot != nil && m.Slot.Kind == ir.DescriptorSlot && !m.Deferred && m.Frame == nil
	}

	for _, st := range b.Stmts {
		switch x := st.(type) {
		case *ir.Line:

		case *ir.Move:
			// The prototype moved in: the whole descriptor, from
			// constant data. From here it is known, and holds nothing.
			if !isDescriptor(x.To.At) {
				break
			}

			d := x.To.At.Slot
			delete(now, d)

			if plainSlot(x.To.At) && x.From.At.Datum != nil && x.To.Length == d.Size {
				now[d] = built{proto: x.From.At.Datum, stmts: []ir.Stmt{st}}
			}

		case *ir.Assign:
			if !isDescriptor(x.To) {
				break
			}

			d := x.To.Slot

			known, ok := now[d]
			if !ok {
				break
			}

			if x.To.Index != nil {
				// (A part of the descriptor chosen as the program runs
				// isn't followed.)
				delete(now, d)

				break
			}

			// An address assigned: one more place the descriptor
			// holds. Any other value is a length or a count.
			if addr, isAddr := x.Value.(*ir.Addr); isAddr {
				known.places = append(slices.Clone(known.places), addr.Of)
			} else {
				known.other = true
			}

			known.stmts = append(slices.Clone(known.stmts), st)
			now[d] = known

		case *ir.Call:
			for _, arg := range x.Args {
				d := addressed(arg)
				if d == nil || d.Kind != ir.DescriptorSlot {
					continue
				}

				if known, ok := now[d]; ok {
					if at == nil {
						at = map[*ir.Call]map[*ir.Slot]built{}
					}

					if at[x] == nil {
						at[x] = map[*ir.Slot]built{}
					}

					at[x][d] = known
				}

				// Given to anything but PLIGRTL, it may come back
				// changed.
				if x.Via != nil || !(Callee{Name: x.Routine}).rtl() {
					delete(now, d)
				}
			}

		default:
			// Any other statement: whatever descriptor it could store
			// into is no longer known. (Statements that store into
			// frame slots name them; none stores into a descriptor
			// slot through an address, since a descriptor's address
			// goes only to calls.)
			forgetStored(st, now)
		}
	}

	return at
}

// forgetStored takes out of now each descriptor slot statement st names
// as a place it stores into.
func forgetStored(st ir.Stmt, now map[*ir.Slot]built) {
	if len(now) == 0 {
		return
	}

	rw := &rewriter{inner: true, writes: true}
	rw.stored = func(m ir.Mem) ir.Mem {
		if m.Slot != nil {
			delete(now, m.Slot)
		}

		return m
	}
	rw.mem = func(m ir.Mem) ir.Mem { return m }

	// (The rewriter changes nothing here: both functions give back what
	// they are given.)
	rw.stmt(st)
}

// storesThrough reports whether a PLIGRTL routine may store through its
// argument n, counted from 0: through the address itself, or through the
// address a descriptor there holds.
//
// A routine that only reads (onlyReads) stores through none. The
// conversions of numbers, PLIG$CVT_xxx(source, target), store through
// the target, the second argument, and only read the source; so a
// number converted to characters (CHARACTER(I), or I assigned to a
// string) isn't taken to have been changed by the conversion. The two
// that convert from characters (PLIG$CVT_FROM_TEXT and
// PLIG$CVT_TEXT_BITS) are left out of that: they raise CONVERSION, and
// an ON-unit's ONSOURCE pseudovariable then stores into the source.
// TRANSLATE stores through its last argument, where its value goes. Any
// other routine may store through any argument.
func storesThrough(name string, n int) bool {
	if onlyReads(name) {
		return false
	}

	switch name {
	case "PLIG$CVT_PF", "PLIG$CVT_FP", "PLIG$CVT_TEXT", "PLIG$CVT_BITS_TEXT", "PLIG$CVT_L_TO_BITS":
		return n == 1

	// TRANSLATE(string, to, from, result) and its form with a table
	// made when compiling: the result alone.
	case ir.StringTranslate:
		return n == 3
	case ir.StringTranslateTable:
		return n == 2
	}

	if strings.HasPrefix(name, "PLIG$CVT_BITS_TO_L") {
		return false
	}

	return true
}
