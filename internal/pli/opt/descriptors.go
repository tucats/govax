package opt

import (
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

	// now is what each descriptor slot holds, for those the block has
	// shown being built.
	now := map[*ir.Slot][]*ir.Slot{}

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
				now[d] = []*ir.Slot{}
			}

		case *ir.Assign:
			if !isDescriptor(x.To) {
				break
			}

			d := x.To.Slot

			list, known := now[d]
			if !known {
				break
			}

			// An address assigned: one more thing the descriptor holds,
			// if it is a slot's. Any other value (a length, a count)
			// changes nothing asked about here.
			if _, isAddr := x.Value.(*ir.Addr); !isAddr {
				break
			}

			if x.To.Index != nil {
				// (A part of the descriptor chosen as the program runs
				// isn't followed.)
				delete(now, d)

				break
			}

			if slot := addressed(x.Value); slot != nil {
				now[d] = append(list, slot)
			}

		case *ir.Call:
			for _, arg := range x.Args {
				d := addressed(arg)
				if d == nil || d.Kind != ir.DescriptorSlot {
					continue
				}

				if list, known := now[d]; known {
					if held == nil {
						held = map[*ir.Call]map[*ir.Slot][]*ir.Slot{}
					}

					if held[x] == nil {
						held[x] = map[*ir.Slot][]*ir.Slot{}
					}

					held[x][d] = list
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

	return held
}

// forgetStored takes out of now each descriptor slot statement st names
// as a place it stores into.
func forgetStored(st ir.Stmt, now map[*ir.Slot][]*ir.Slot) {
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
// an ON-unit's ONSOURCE pseudovariable then stores into the source. Any
// other routine may store through any argument.
func storesThrough(name string, n int) bool {
	if onlyReads(name) {
		return false
	}

	switch name {
	case "PLIG$CVT_PF", "PLIG$CVT_FP", "PLIG$CVT_TEXT", "PLIG$CVT_BITS_TEXT", "PLIG$CVT_L_TO_BITS":
		return n == 1
	}

	if strings.HasPrefix(name, "PLIG$CVT_BITS_TO_L") {
		return false
	}

	return true
}
