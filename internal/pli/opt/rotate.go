package opt

import (
	"slices"

	"github.com/tucats/govax/internal/pli/ir"
)

// Loop rotation: the test at the bottom.
//
//	DO K = 1 TO 40;
//	    S = S + K;
//	END;
//
// A DO, as lowering writes it, tests at its top: every trip runs the test,
// a branch around the jump out, the body, and a jump back.
//
//	        MOVL    #1,T.K(FP)
//	T.$2:   CMPL    T.K(FP),#40         ; DO's test
//	        BLEQ    T.$3
//	        BRW     T.$1
//	T.$3:   ADDL2   T.K(FP),T.S(FP)
//	        ADDL2   #1,T.K(FP)
//	        BRW     T.$2
//	T.$1:
//
// With the test moved below the body, each trip runs one branch, back, and
// the first way in jumps to the test:
//
//	        MOVL    #1,T.K(FP)
//	        BRB     T.$2
//	T.$3:   ADDL2   T.K(FP),T.S(FP)
//	        ADDL2   #1,T.K(FP)
//	T.$2:   CMPL    T.K(FP),#40
//	        BLEQ    T.$3
//	T.$1:
//
// But the jump in lands between the step and the test, which keeps the
// instruction passes from joining them. So where the test is only a
// comparison, the way in gets a copy of it instead of the jump, and the
// test at the bottom is reached only from the body:
//
//	        MOVL    #1,T.K(FP)
//	        CMPL    T.K(FP),#40
//	        BGTR    T.$1
//	T.$3:   ADDL2   T.K(FP),T.S(FP)
//	        INCL    T.K(FP)
//	        CMPL    T.K(FP),#40
//	        BLEQ    T.$3
//	T.$1:
//
// which the instruction passes then close with one AOBLEQ (macgen's
// Branches). The copy reads what the test read, when the test read it. No statement changes, and none runs at another time: the
// test runs when it did, the body when it did. Only where the blocks lie
// changes, which the terminators don't depend on (they name both ways). So
// this is always correct, and needs no analysis of what the test reads.
// The price is the one jump on the way in, which a loop of even one trip
// has earned back.
//
// A loop gets it if its header can leave the loop by a branch, and a latch
// goes back to it by a jump (a latch that branches is a test at the bottom
// already). The header goes just after the latch: nothing fell through
// into what came after the latch, since it ended in a jump, and the
// header's own way out now usually falls through to it. A loop the routine
// starts with isn't moved, since the first block is the entry; nor one
// whose header is another way in (an exported block, an ENTRY's
// prologue), whose label stays where code from outside expects it, though
// its place in the file wouldn't matter to them, for simplicity.

// Rotate is the pass.
func Rotate(r *ir.Routine) {
	if len(r.Blocks) == 0 {
		return
	}

	g := NewGraph(r)

	for _, l := range g.Loops {
		if g.IsEntry(l.Header) {
			continue
		}

		exit := headerExit(l)
		if exit == nil {
			continue
		}

		if latch := lastJumpingLatch(r, l); latch != nil {
			rotate(r, l.Header, latch)
			copyTest(g, l)
			joinTest(r, l.Header)
		}
	}
}

// headerExit is where loop l's header goes if it leaves the loop by a
// branch, the other way going on in the loop; nil otherwise.
func headerExit(l *Loop) *ir.Block {
	b, ok := l.Header.End.(*ir.Branch)
	if !ok {
		return nil
	}

	switch {
	case l.Contains(b.Then) && !l.Contains(b.Else):
		return b.Else
	case l.Contains(b.Else) && !l.Contains(b.Then):
		return b.Then
	}

	return nil
}

// lastJumpingLatch is loop l's last latch in layout that goes back to the
// header by a jump, nil if there's none, or if the header follows it
// already.
func lastJumpingLatch(r *ir.Routine, l *Loop) *ir.Block {
	var last *ir.Block

	at := -1

	for _, latch := range l.Latches {
		if _, jumps := latch.End.(*ir.Jump); !jumps {
			continue
		}

		if i := slices.Index(r.Blocks, latch); i > at {
			at, last = i, latch
		}
	}

	if last != nil && at+1 < len(r.Blocks) && r.Blocks[at+1] == l.Header {
		return nil
	}

	return last
}

// rotate lays out header just after latch.
func rotate(r *ir.Routine, header, latch *ir.Block) {
	rest := slices.DeleteFunc(slices.Clone(r.Blocks), func(b *ir.Block) bool { return b == header })
	at := slices.Index(rest, latch)

	r.Blocks = slices.Insert(rest, at+1, header)
}

// copyTest gives each way into loop l from outside it that jumps to the
// header a copy of the header's test, if the header is only that test
// (and the source lines it starts, which the copy needn't show).
func copyTest(g *Graph, l *Loop) {
	header := l.Header

	for _, st := range header.Stmts {
		if _, ok := st.(*ir.Line); !ok {
			return
		}
	}

	branch := header.End.(*ir.Branch)

	for _, p := range g.Preds(header) {
		if l.Contains(p) {
			continue
		}

		if jump, ok := p.End.(*ir.Jump); !ok || jump.To != header {
			continue
		}

		if test, ok := ir.CloneCond(branch.If); ok {
			p.End = &ir.Branch{If: test, Then: branch.Then, Else: branch.Else}
		}
	}
}

// joinTest makes the test at the bottom of a rotated loop part of the
// latch before it, when the latch is the only way to it: the step and the
// test then end one block, which the code generator closes with one ACBL
// for a BY loop of a variable step (optforms.go). The test's source line
// comments, already written at the DO, go.
func joinTest(r *ir.Routine, header *ir.Block) {
	at := slices.Index(r.Blocks, header)
	if at < 1 {
		return
	}

	latch := r.Blocks[at-1]

	if jump, ok := latch.End.(*ir.Jump); !ok || jump.To != header {
		return
	}

	for _, st := range header.Stmts {
		if _, ok := st.(*ir.Line); !ok {
			return
		}
	}

	for _, b := range r.Blocks {
		if b != latch && slices.Contains(ir.Successors(b.End), header) {
			return
		}

		if b.Exported && b == header {
			return
		}
	}

	if slices.ContainsFunc(labelledBlocks(r), func(b *ir.Block) bool { return b == header }) {
		return
	}

	latch.End = header.End
	r.Blocks = slices.Delete(r.Blocks, at, at+1)
}
