package opt

import (
	"slices"

	"github.com/tucats/govax/internal/pli/ir"
)

// A conversion's value stored straight into its variable.
//
// Lowering converts into a temporary and then assigns the temporary:
//
//	GET LIST(N);
//
//	$T4 = cvt($P1)        CVTPL  #31,$P1(FP),$T4(FP)
//	N = $T4               MOVL   $T4(FP),N(FP)
//
// It does so because the target might need a conversion of its own (a
// FIXED BINARY(15) variable does). Where the target is a longword
// variable and the assignment is a plain copy, the conversion can store
// into the variable itself:
//
//	N = cvt($P1)          CVTPL  #31,$P1(FP),N(FP)
//
// forward.go does this for an assignment of a value (it carries the
// value to where it is read). A conversion from packed decimal or from
// floating point isn't a value in this compiler's intermediate code but
// a statement with a place to put its result, so it is that place which
// changes here. (A register is no help with these two: CVTPL changes R0
// to R3 itself, so its temporary can't be in any of them.)
//
// # When
//
//   - the copy is the very next statement (source line marks aside);
//   - nothing else reads what the conversion stored: the copy is the
//     only read of that life of the temporary (its web, webs.go);
//   - and the variable is a longword slot of the routine's own frame.
//
// # What changes for the program
//
// Nothing, unless the conversion overflows. Then FIXEDOVERFLOW is raised
// as before; an ON-unit that returns finds the variable with the same
// value as before (the low 32 bits, which the copy would have carried);
// one that leaves by a GOTO finds the variable already changed, where
// before only the temporary was. PL/I leaves the target of an assignment
// that raised a condition undefined.

// storeDirect makes each conversion that only feeds a copy store into
// the copy's target.
func storeDirect(r *ir.Routine, s *Storage) {
	if !flat(r) {
		return
	}

	// The temporaries that could be such a conversion's: those the
	// routine reads and stores only whole, and only by its own
	// statements.
	temps := map[*ir.Slot]bool{}

	for slot := range cellCandidates(r, s) {
		if (slot.Kind == ir.Temporary || slot.Kind == ir.Control) && !s.sum.given(slot) {
			temps[slot] = true
		}
	}

	if len(temps) == 0 {
		return
	}

	// (Found only if some conversion is followed by its copy.)
	var ws *webSet

	for _, b := range r.Blocks {
		for i := 0; i < len(b.Stmts); i++ {
			var to *ir.Mem

			switch x := b.Stmts[i].(type) {
			case *ir.PackedToLong:
				to = &x.To
			case *ir.FloatToLong:
				to = &x.To
			}

			if to == nil || !plainSlot(*to) || !temps[to.Slot] {
				continue
			}

			// The next statement that isn't a line mark.
			j := i + 1
			for j < len(b.Stmts) {
				if _, isLine := b.Stmts[j].(*ir.Line); !isLine {
					break
				}

				j++
			}

			if j == len(b.Stmts) {
				continue
			}

			copied, ok := b.Stmts[j].(*ir.Assign)
			if !ok || !plainSlot(copied.To) {
				continue
			}

			target := copied.To.Slot
			load, ok := copied.Value.(*ir.Load)

			if !ok || load.W != ir.Long || !plainSlot(load.From) || load.From.Slot != to.Slot ||
				target == to.Slot || target.Size != 4 || target.Routine != r || target.Arg != 0 || target.InRegister || target.Indirect {
				continue
			}

			if ws == nil {
				ws = findWebs(r, NewGraph(r), temps, nil)
			}

			// The conversion's store and the copy's read, alone in
			// their web.
			w := ws.stored[siteSlot{site{b, i}, to.Slot}]
			if w == nil || w.entry || len(w.stores) != 1 || len(w.reads) != 1 || w.reads[0] != (site{b, j}) {
				continue
			}

			to.Slot = target
			b.Stmts = slices.Delete(b.Stmts, j, j+1)

			// (The webs name statements by their places, which have
			// moved: found again for the next one.)
			ws = nil
		}
	}
}
