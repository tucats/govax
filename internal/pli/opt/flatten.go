package opt

import (
	"slices"
	"strconv"

	"github.com/tucats/govax/internal/pli/ir"
)

// Flattening: every test a routine makes becomes the end of a basic block.
//
// # Background, for a reader new to this
//
// The optimizer sees a routine as a graph of basic blocks. A basic block
// is a run of statements with one way in, at its top, and one way out, at
// its bottom (its terminator: a jump, a two-way branch, a return). Inside
// a block every statement runs if the first one does, in order. That is
// what makes a block easy to reason about: "this value was stored three
// statements ago and nothing since has changed it" is a fact about one
// straight line of code.
//
// Lowering (package ir) breaks that rule in two places, for its own
// convenience:
//
//   - a When statement holds a test and two lists of statements, one run
//     if the test holds and the other if it doesn't. ABS(X), MAX, MIN,
//     and MOD are lowered this way: ABS(X) is "T = X; When X < 0 then
//     T = -X".
//   - a comparison can carry Before statements, which run just before the
//     comparison is made and so only if the test gets that far. In
//     "IF A > 0 | F(B) > 0", F is called only if A > 0 fails, so its call
//     is a Before statement of the second comparison.
//
// Both are control flow hidden inside one statement or one terminator. A
// pass looking at the block sees a statement that may or may not store
// into T, and has to assume the worst about it; most passes simply skip
// such statements (the rewriter's "inner" switch in rewrite.go exists for
// that). So the code inside them, which is often the hottest code of a
// numeric procedure, was never improved.
//
// # What this pass does
//
// It rewrites both forms as ordinary blocks and branches, which is what
// the code generator would have written for them anyway, in the same
// order:
//
//	IF ABS(X) > LIMIT | F(Y) > 0 THEN ...
//
// as lowered, one block:
//
//	B1:  branch on  [$F1 = X; When X < 0 then $F1 = -X]  $F1 > LIMIT
//	            or  [$T1 = F(Y)]                          $T1 > 0
//
// and flattened, five:
//
//	B1:  $F1 = X
//	     if X < 0 goto B2 else B3
//	B2:  $F1 = -X
//	     goto B3
//	B3:  if $F1 > LIMIT goto THEN else B4
//	B4:  $T1 = F(Y)
//	     if $T1 > 0 goto THEN else ELSE
//
// No statement is added, removed, or run at another time, so this is
// always correct; it changes only how the same code is described. The
// instructions the code generator writes are the same ones (a test, a
// conditional branch, the statements), and the instruction passes take
// out any jump to the next instruction as they always have.
//
// # What it leaves alone
//
// A test joined by & or | whose parts run no statements stays one branch:
//
//	IF (STEP >= 0 & I <= LIMIT) | (STEP < 0 & I >= LIMIT) THEN GOTO BODY
//
// is how lowering writes a DO loop's test, and the code generator
// recognizes that whole shape to close the loop with one ACBL instruction
// (codegen's addCompareBranch). Splitting it would hide the shape and
// gain nothing, since its parts are plain values that the passes already
// see.
//
// # Where it runs
//
// After loop rotation (rotate.go), which wants a loop's test still in one
// block so that it can move the block below the loop's body, and before
// everything else. No later pass makes a When or a Before statement, so
// the passes after this one never meet either.

// Flatten is the pass.
func Flatten(r *ir.Routine, _ *Storage) {
	f := &flattener{next: nextBlockNumber(r)}

	// Each block is flattened where it stands, and the blocks made from it
	// go straight after it in the layout, in the order their code ran
	// inside it. Keeping them together matters for more than tidiness: the
	// MACRO file shows each source line as a comment before its code, and a
	// traceback takes an instruction's line from the last such comment
	// before it, so a piece of a statement must not drift away from the
	// statement's comment.
	var layout []*ir.Block

	for _, b := range r.Blocks {
		f.made = nil
		f.block(b)

		layout = append(layout, b)
		layout = append(layout, f.made...)
	}

	r.Blocks = layout
}

// flattener is the pass's state for one routine.
type flattener struct {
	// next numbers the next block made: blocks are named B1, B2, ... in
	// dumps, and a new one must have a name no other has.
	next int

	// made are the blocks made so far from the block being flattened, in
	// the order they go in the layout.
	made []*ir.Block

	// scope is the block being flattened's Inline: its pieces are code
	// of the same routine, expanded at the same call.
	scope *ir.Inline
}

// nextBlockNumber is a number higher than any in the routine's blocks'
// names.
func nextBlockNumber(r *ir.Routine) int {
	n := len(r.Blocks)

	for _, b := range r.Blocks {
		// Names are a letter and a number, with a letter after it for a
		// block a pass made (a preheader is B12P): take the digits.
		digits := 0
		for digits+1 < len(b.Name) && b.Name[digits+1] >= '0' && b.Name[digits+1] <= '9' {
			digits++
		}

		if k, err := strconv.Atoi(b.Name[min(1, len(b.Name)):min(1+digits, len(b.Name))]); err == nil && k > n {
			n = k
		}
	}

	return n + 1
}

// newBlock makes a block that isn't in the layout yet: the caller appends
// it to f.made at its place.
func (f *flattener) newBlock(note string, stmts []ir.Stmt, end ir.Terminator) *ir.Block {
	b := &ir.Block{Name: "B" + strconv.Itoa(f.next), Note: note, Stmts: stmts, End: end, Inline: f.scope}
	f.next++

	return b
}

// block flattens block b: its first When statement is taken apart, which
// leaves b ending just before it, and the pieces, new blocks, are
// flattened in turn (the statements after the When may hold another).
//
// A When at statement i,
//
//	b:     s0 ... s(i-1);  When c then T... else E...;  s(i+1) ...;  end
//
// becomes
//
//	b:     s0 ... s(i-1);  if c goto then else other
//	then:  T...;           goto rest
//	other: E...;           goto rest        (only if there is an Else)
//	rest:  s(i+1) ...;     end
//
// with "other" being rest itself when the When has no Else.
func (f *flattener) block(b *ir.Block) {
	f.scope = b.Inline

	for i, st := range b.Stmts {
		w, ok := st.(*ir.When)
		if !ok {
			continue
		}

		rest := f.newBlock("", slices.Clone(b.Stmts[i+1:]), b.End)
		then := f.newBlock("", w.Then, &ir.Jump{To: rest})
		other := rest

		if len(w.Else) > 0 {
			other = f.newBlock("", w.Else, &ir.Jump{To: rest})
		}

		// b now ends with the When's test. The three-index slice keeps a
		// later append to b.Stmts from writing over the statements rest
		// was given a copy of.
		b.Stmts, b.End = b.Stmts[:i:i], &ir.Branch{If: w.If, Then: then, Else: other}

		// The order below is the layout's: the test's own blocks (if its
		// condition runs statements), then the Then part and whatever is
		// made from it, the Else part, and last the rest.
		f.test(b)

		f.made = append(f.made, then)
		f.block(then)

		if other != rest {
			f.made = append(f.made, other)
			f.block(other)
		}

		f.made = append(f.made, rest)
		f.block(rest)

		return
	}

	// No When among the statements: only the terminator is left to do.
	f.test(b)
}

// test flattens block b's terminator, if it is a branch whose condition
// runs statements (hasBefore). The condition is a tree of comparisons
// joined by And, Or, and Not; each step takes the top of the tree apart:
//
//	if not c goto T else E      is   if c goto E else T
//
//	if l & r goto T else E      is   b:     if l goto right else E
//	                                 right: if r goto T else E
//
//	if l | r goto T else E      is   b:     if l goto T else right
//	                                 right: if r goto T else E
//
// which is the rule PL/I's 12.3 allows and lowering already follows: the
// right side of & is looked at only if the left side holds, of | only if
// it doesn't. A lone comparison's Before statements are simply moved to
// the end of the block, where they run just before the comparison, as
// they did.
func (f *flattener) test(b *ir.Block) {
	branch, ok := b.End.(*ir.Branch)
	if !ok || !hasBefore(branch.If) {
		return
	}

	switch c := branch.If.(type) {
	case *ir.Not:
		b.End = &ir.Branch{If: c.Of, Then: branch.Else, Else: branch.Then}
		f.test(b)

	case *ir.And:
		right := f.newBlock("", nil, &ir.Branch{If: c.Right, Then: branch.Then, Else: branch.Else})
		b.End = &ir.Branch{If: c.Left, Then: right, Else: branch.Else}

		// The left side's blocks come before the right side's, as its
		// code does.
		f.test(b)
		f.made = append(f.made, right)
		f.test(right)

	case *ir.Or:
		right := f.newBlock("", nil, &ir.Branch{If: c.Right, Then: branch.Then, Else: branch.Else})
		b.End = &ir.Branch{If: c.Left, Then: branch.Then, Else: right}

		f.test(b)
		f.made = append(f.made, right)
		f.test(right)

	default:
		// One comparison. Its statements may themselves hold a When (ABS
		// inside a test), so the block is looked through again.
		before := takeBefore(branch.If)
		b.Stmts = append(b.Stmts, before...)

		if slices.ContainsFunc(before, isWhen) {
			f.block(b)
		}
	}
}

// isWhen reports whether a statement is a When.
func isWhen(s ir.Stmt) bool {
	_, ok := s.(*ir.When)

	return ok
}

// hasBefore reports whether any comparison in a condition runs statements
// before it compares.
func hasBefore(c ir.Cond) bool {
	switch c := c.(type) {
	case *ir.And:
		return hasBefore(c.Left) || hasBefore(c.Right)
	case *ir.Or:
		return hasBefore(c.Left) || hasBefore(c.Right)
	case *ir.Not:
		return hasBefore(c.Of)
	case *ir.Cmp:
		return len(c.Before) > 0
	case *ir.TextCmp:
		return len(c.Before) > 0
	case *ir.DecimalCmp:
		return len(c.Before) > 0
	case *ir.FloatCmp:
		return len(c.Before) > 0
	}

	return false
}

// takeBefore takes a comparison's Before statements out of it and returns
// them.
func takeBefore(c ir.Cond) []ir.Stmt {
	var list []ir.Stmt

	switch c := c.(type) {
	case *ir.Cmp:
		list, c.Before = c.Before, nil
	case *ir.TextCmp:
		list, c.Before = c.Before, nil
	case *ir.DecimalCmp:
		list, c.Before = c.Before, nil
	case *ir.FloatCmp:
		list, c.Before = c.Before, nil
	}

	return list
}
