package opt

import (
	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/pli/strfn"
)

// Constant sets: a STATIC string that nothing changes, taken for the
// constant it is.
//
// # The idea
//
// TRANSLATE, SEARCH, and VERIFY work through a table of 256 bytes, one
// for each character code, which says what each character becomes or
// whether it is one of a set. Where the set is a constant, lowering
// makes the table when compiling (ir's lowerstringfns.go):
//
//	IF VERIFY(TEXT, '0123456789') = 0 THEN ...
//
// calls PLIG$VERIFY_T with the table's address, which is one SPANC
// instruction and little else. But programs name their sets:
//
//	DECLARE UPPER CHARACTER(26) STATIC INITIAL('ABCDEFGHIJKLMNOPQRSTUVWXYZ');
//	DECLARE LOWER CHARACTER(26) STATIC INITIAL('abcdefghijklmnopqrstuvwxyz');
//	...
//	NAME = TRANSLATE(NAME, UPPER, LOWER);
//
// UPPER is a variable. Lowering can't know that no statement anywhere
// assigns to it, so PLIG$TRANSLATE is given the two variables and builds
// the same table, 256 bytes and then a pass over the sets, at every
// call. PCALC, which is written this way, spent 4.6% of its
// instructions doing that.
//
// This step looks at the whole compilation. A STATIC variable that isn't
// EXTERNAL can be changed only by the compilation's own code, and only
// in ways the code shows: a store into it, or its address given to
// something that might store through it. If there is none of either,
// the variable holds its INITIAL value for as long as the program runs,
// and a call that uses it as a set is rewritten as lowering would have
// written it for the constant.
//
// # When a variable is taken to be constant
//
//   - it is INTERNAL STATIC (READONLY or not), with an INITIAL value that
//     is characters;
//   - no statement of any routine stores into any part of it;
//   - its address appears nowhere but as an argument of a PLIGRTL
//     routine that can't store through that argument (storesThrough),
//     or in a descriptor that goes only to such arguments. Anything
//     else (ADDR, an argument of a procedure, a descriptor a procedure
//     is given, a descriptor the routine's own code reads) and the
//     variable is left alone: whoever has the address could change it.
//
// The check is made after flatten.go, when every statement is a
// statement of a block, and before any pass that changes one: the code
// is as lowering wrote it, with every descriptor built just before the
// call that takes it (descriptors.go).
//
// # What is rewritten
//
// A call of PLIG$TRANSLATE, PLIG$SEARCH, or PLIG$VERIFY whose set (for
// TRANSLATE, both sets) is described, at the call, as the whole or a
// fixed part of such a variable: the routine's _T form, with the table
// among the routine's constants, made by the functions' one definition
// (internal/pli/strfn), exactly as lowering makes it. The statements
// that built the set's descriptor go too, where it is plain that nothing
// else reads the descriptor before it is built again.

// ConstantSets is the step, on the whole program. A routine with
// statements inside statements (one flatten.go hasn't been through)
// leaves every variable a variable: the walks below look at blocks'
// own statements.
func ConstantSets(prog *ir.Program) {
	for _, r := range prog.Routines {
		if !flat(r) {
			return
		}
	}

	// The candidates: INTERNAL STATIC variables with characters in their
	// INITIAL values.
	candidates := map[*ir.Static]bool{}

	for _, s := range prog.Statics {
		if s.Home != sema.StaticHome && s.Home != sema.ReadOnlyHome {
			continue
		}

		for _, p := range s.Pieces {
			if p.Kind == ir.TextPiece {
				candidates[s] = true
			}
		}
	}

	if len(candidates) == 0 {
		return
	}

	changed := changedStatics(prog, candidates)

	for _, r := range prog.Routines {
		c := &setRewriter{r: r, changed: changed, candidates: candidates}
		c.rewrite()
	}
}

// changedStatics are the candidates that something in the program may
// change (the file's comment, "When a variable is taken to be
// constant").
func changedStatics(prog *ir.Program, candidates map[*ir.Static]bool) map[*ir.Static]bool {
	changed := map[*ir.Static]bool{}
	sum := Summarize(prog)

	// harmless reports whether argument n of a call can't be stored
	// through: a PLIGRTL routine's, that only reads it.
	harmless := func(call *ir.Call, n int) bool {
		return call.Via == nil && (Callee{Name: call.Routine}).rtl() && !storesThrough(call.Routine, n)
	}

	isStatic := func(v ir.Value) *ir.Static {
		if a, ok := v.(*ir.Addr); ok && a.Of.Static != nil && !a.Of.Deferred {
			return a.Of.Static
		}

		return nil
	}

	for _, r := range prog.Routines {
		st := NewStorage(r, sum)

		// Every mention of a candidate's address, and of each
		// descriptor slot's; those accounted for below are taken off,
		// and what is left condemns.
		addresses := map[*ir.Static]int{}
		descriptors := map[*ir.Slot]int{}

		// ever are the candidates each descriptor slot is ever given
		// the address of, and read the descriptor slots the routine's
		// own code reads (the code of a procedure expanded in line
		// would; none is, this early, but the rule is the rule).
		ever := map[*ir.Slot]map[*ir.Static]bool{}
		read := map[*ir.Slot]bool{}

		count := &rewriter{
			inner: true,
			value: func(v ir.Value) ir.Value {
				if s := isStatic(v); s != nil {
					addresses[s]++
				}

				if d := addressed(v); d != nil && d.Kind == ir.DescriptorSlot {
					descriptors[d]++
				}

				return v
			},
			mem: func(m ir.Mem) ir.Mem {
				if m.Slot != nil && m.Slot.Kind == ir.DescriptorSlot {
					read[m.Slot] = true
				}

				return m
			},
		}

		for _, b := range r.Blocks {
			for _, stmt := range b.Stmts {
				count.stmt(stmt)

				for _, p := range st.StmtEffects(stmt).Writes {
					if p.Kind == InStatic && p.Static != nil {
						changed[p.Static] = true
					}
				}

				if a, ok := stmt.(*ir.Assign); ok {
					if s := isStatic(a.Value); s != nil && a.To.Slot != nil && a.To.Slot.Kind == ir.DescriptorSlot && !a.To.Deferred {
						if ever[a.To.Slot] == nil {
							ever[a.To.Slot] = map[*ir.Static]bool{}
						}

						ever[a.To.Slot][s] = true
						addresses[s]--
					}
				}
			}

			count.term(b.End)

			for _, p := range st.TermEffects(b.End).Writes {
				if p.Kind == InStatic && p.Static != nil {
					changed[p.Static] = true
				}
			}
		}

		// Where the addresses and the descriptors go.
		for _, b := range r.Blocks {
			at := descriptorsBuilt(b)

			for _, stmt := range b.Stmts {
				call, ok := stmt.(*ir.Call)
				if !ok {
					continue
				}

				for n, arg := range call.Args {
					if s := isStatic(arg); s != nil {
						addresses[s]--

						if !harmless(call, n) {
							changed[s] = true
						}
					}

					d := addressed(arg)
					if d == nil || d.Kind != ir.DescriptorSlot {
						continue
					}

					descriptors[d]--

					if harmless(call, n) {
						continue
					}

					// Something that may store through what the
					// descriptor holds: at this call if the block shows
					// it, else anything it is ever given.
					if known, shown := at[call][d]; shown {
						for _, m := range known.places {
							if m.Static != nil {
								changed[m.Static] = true
							}
						}
					} else {
						for s := range ever[d] {
							changed[s] = true
						}
					}
				}
			}
		}

		for s, left := range addresses {
			if left != 0 {
				changed[s] = true
			}
		}

		for d, statics := range ever {
			if descriptors[d] != 0 || read[d] || sum.taken[d] {
				for s := range statics {
					changed[s] = true
				}
			}
		}
	}

	for s := range changed {
		if !candidates[s] {
			delete(changed, s)
		}
	}

	return changed
}

// setRewriter rewrites one routine's calls that use constant sets.
type setRewriter struct {
	r          *ir.Routine
	changed    map[*ir.Static]bool
	candidates map[*ir.Static]bool

	// tables are the tables made, by their bytes: one datum for each
	// different table.
	tables map[string]*ir.Datum
}

// rewrite goes through the routine's blocks.
func (c *setRewriter) rewrite() {
	for _, b := range c.r.Blocks {
		at := descriptorsBuilt(b)
		if len(at) == 0 {
			continue
		}

		drop := map[ir.Stmt]bool{}

		for _, stmt := range b.Stmts {
			call, ok := stmt.(*ir.Call)
			if !ok || call.Via != nil {
				continue
			}

			switch {
			case call.Routine == ir.StringTranslate && len(call.Args) == 4:
				to, ok := c.set(at[call], call.Args[1])
				if !ok {
					continue
				}

				// The third argument is 0 for TRANSLATE(s, to).
				from, hasFrom := "", true

				if k, isConst := call.Args[2].(*ir.Const); isConst && k.Value == 0 {
					hasFrom = false
				} else if from, ok = c.set(at[call], call.Args[2]); !ok {
					continue
				}

				table := strfn.Translate(strfn.Collate(), to, from, hasFrom)

				c.forget(b, at[call], drop, call.Args[1], call.Args[2])
				call.Routine = ir.StringTranslateTable
				call.Args = []ir.Value{call.Args[0], c.table(table), call.Args[3]}

			case (call.Routine == ir.StringSearch || call.Routine == ir.StringVerify) && len(call.Args) == 2:
				set, ok := c.set(at[call], call.Args[1])
				if !ok {
					continue
				}

				table := make([]byte, 256)
				for i := 0; i < len(set); i++ {
					table[set[i]] = 1
				}

				c.forget(b, at[call], drop, call.Args[1])

				if call.Routine == ir.StringSearch {
					call.Routine = ir.StringSearchTable
				} else {
					call.Routine = ir.StringVerifyTable
				}

				call.Args = []ir.Value{call.Args[0], c.table(string(table))}
			}
		}

		if len(drop) > 0 {
			kept := b.Stmts[:0:0]

			for _, stmt := range b.Stmts {
				if !drop[stmt] {
					kept = append(kept, stmt)
				}
			}

			b.Stmts = kept
		}
	}
}

// set is the characters of the set an argument describes, if the
// argument is the address of a descriptor the block built as a character
// string that is the whole or a fixed part of a constant STATIC
// variable.
func (c *setRewriter) set(at map[*ir.Slot]built, arg ir.Value) (string, bool) {
	d := addressed(arg)
	if d == nil || d.Kind != ir.DescriptorSlot {
		return "", false
	}

	known, ok := at[d]
	if !ok || known.other || len(known.places) != 1 || known.proto == nil || known.proto.Kind != ir.DescriptorDatum {
		return "", false
	}

	desc := known.proto.Descriptor
	if desc == nil || desc.Class != ir.ClassS || desc.Dtype != ir.DtypeT || desc.Points != nil {
		return "", false
	}

	m := known.places[0]
	if m.Static == nil || m.Slot != nil || m.Datum != nil || m.Deferred || m.Index != nil || m.Bit != nil || m.Frame != nil ||
		!c.candidates[m.Static] || c.changed[m.Static] {
		return "", false
	}

	// The characters, from the INITIAL value's piece that holds them
	// all.
	for _, p := range m.Static.Pieces {
		if p.Kind == ir.TextPiece && m.Offset >= p.Offset && m.Offset+desc.Length <= p.Offset+len(p.Text) {
			return p.Text[m.Offset-p.Offset : m.Offset-p.Offset+desc.Length], true
		}
	}

	return "", false
}

// table is the address of a table among the routine's constants.
func (c *setRewriter) table(bytes string) ir.Value {
	if c.tables == nil {
		c.tables = map[string]*ir.Datum{}
	}

	d := c.tables[bytes]
	if d == nil {
		d = &ir.Datum{Name: newDatumName(c.r), Kind: ir.TextDatum, Text: bytes}
		c.tables[bytes] = d
		c.r.Data = append(c.r.Data, d)
	}

	return &ir.Addr{Of: ir.Mem{Datum: d}}
}

// forget marks for removal the statements that built the descriptors the
// arguments given are the addresses of, which the rewritten call no
// longer takes: where the descriptor slot is plainly not read again
// before it is built anew. That is so if the block's next mention of the
// slot is the move of a prototype into it, or the block has none and
// every block's first mention of it is such a move (lowering builds a
// descriptor in the block that uses it).
func (c *setRewriter) forget(b *ir.Block, at map[*ir.Slot]built, drop map[ir.Stmt]bool, args ...ir.Value) {
	for _, arg := range args {
		d := addressed(arg)
		if d == nil || d.Kind != ir.DescriptorSlot {
			continue
		}

		known, ok := at[d]
		if !ok || len(known.stmts) == 0 {
			continue
		}

		// The mentions of d in this block after its last building
		// statement. The call itself is the first.
		last := known.stmts[len(known.stmts)-1]
		after, calls, safe := false, 0, true

		for _, stmt := range b.Stmts {
			if stmt == last {
				after = true

				continue
			}

			if !after || !namesSlot(stmt, d) {
				continue
			}

			if calls == 0 {
				calls++

				continue
			}

			safe = isPrototypeMove(stmt, d)

			break
		}

		if mentionsTerm(b.End, d) {
			safe = false
		}

		// And in every other block, the first mention builds it.
		for _, other := range c.r.Blocks {
			if !safe {
				break
			}

			if other == b {
				continue
			}

			for _, stmt := range other.Stmts {
				if namesSlot(stmt, d) {
					safe = isPrototypeMove(stmt, d)

					break
				}
			}

			if safe && mentionsTerm(other.End, d) {
				first := true

				for _, stmt := range other.Stmts {
					if namesSlot(stmt, d) {
						first = false
					}
				}

				if first {
					safe = false
				}
			}
		}

		if !safe {
			continue
		}

		for _, stmt := range known.stmts {
			drop[stmt] = true
		}
	}
}

// isPrototypeMove reports whether a statement moves a whole descriptor
// from constant data into slot d: where a descriptor's building starts.
func isPrototypeMove(st ir.Stmt, d *ir.Slot) bool {
	move, ok := st.(*ir.Move)

	return ok && plainSlot(move.To.At) && move.To.At.Slot == d && move.From.At.Datum != nil && move.To.Length == d.Size
}

// namesSlot reports whether a statement names slot d in any way.
func namesSlot(st ir.Stmt, d *ir.Slot) bool {
	found := false

	(&copier{place: func(m ir.Mem) ir.Mem {
		if m.Slot == d {
			found = true
		}

		return m
	}}).stmt(st)

	return found
}

// mentionsTerm is namesSlot for a terminator.
func mentionsTerm(t ir.Terminator, d *ir.Slot) bool {
	found := false

	(&copier{place: func(m ir.Mem) ir.Mem {
		if m.Slot == d {
			found = true
		}

		return m
	}}).term(t)

	return found
}
