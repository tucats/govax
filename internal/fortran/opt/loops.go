package opt

// Natural loops. An edge from N to H is a back edge if H dominates N: control has
// to pass H to get to N, and N goes back to H. The natural loop of that edge is H
// and every block that can reach N without going through H. Since H dominates N,
// each of those blocks is dominated by H too, so H is the loop's only way in. That
// one way in is what makes a loop safe to work on: code put just before H runs once
// before the loop, on every path into it.
//
// The definition doesn't care what the source said. In
//
//	      DO 10 I = 1, N
//	         IF (A(I) .LT. 0.0) GO TO 100
//	   50    B(I) = A(I)
//	   10 CONTINUE
//	      STOP
//	  100 A(I) = 0.0
//	      GO TO 50
//
// the block at label 100 is far from the DO in the text, but it can reach the
// loop's end without going through the top of the loop, so it is in the loop. This
// is the extended range of section 5.3.1.4 of the language manual. If some other path
// could also reach label 100 from outside the loop, the top wouldn't dominate it
// and it would be a second way in: the back edge wouldn't be one, and the graph
// lists the edge as Irreducible rather than pretend.
//
// Two back edges to one header are one loop, as when two GO TOs go back to the top
// of a GO TO loop. Any two loops with different headers are either nested or have
// no block in common.
//
// The loops themselves are internal/flow's (graph.go): a Loop's Header is its only
// way in, its Blocks are in the graph's Order (the header first), its Latches are the
// blocks with an edge back to the header, its Exits the edges from a block in it to
// one outside, its Parent the smallest loop it is inside, its Children those
// immediately inside it, and its Depth how many loops it is in, itself included;
// Contains says whether a block is in it, and the graph's LoopOf is the smallest loop
// a block is in.
