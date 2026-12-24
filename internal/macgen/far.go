package macgen

// Far gives a routine's branches the reach they need, in a routine too long
// for them all to have it.
//
// The code generators write every jump to another part of a routine as BRW,
// a branch whose operand is the distance to its target as a 16-bit word: it
// reaches 32,767 bytes either way. That is more than nearly any routine is
// long. But a routine may be longer, and then a BRW from one end of a long
// loop or a long IF to the other doesn't reach, which MACRO refuses to
// assemble (it won't choose a longer instruction itself):
//
//	T.$2:                       the loop's start
//	        ...                 40,000 bytes of statements
//	        BRW     T.$2        too far
//
// JMP takes any address, as an operand like any other, here a longword's
// distance from the instruction (L^, written so that MACRO doesn't choose a
// word's for a target it hasn't seen yet):
//
//	JMP     L^T.$2
//
// It is three bytes longer than a BRW, so it is only what a BRW that might
// not reach becomes, and a routine that is short enough, as nearly all are,
// is left exactly as it was.
//
// "Might not": a pass doesn't know what MACRO will assemble each instruction
// to, only the most it could be (Bound). A distance added up from those is
// never too small, so a BRW that reaches by them does reach; one that doesn't
// by them might have, and is a JMP anyway.
//
// Making a BRW a JMP moves everything after it three bytes, which may put
// another BRW out of reach: the pass goes round until a round changes
// nothing.
//
// Far runs before Branches, never after: Branches chooses short forms from
// distances that only shrink as it works, and a pass that lengthens code
// after it would break what it found. (Branches doesn't look for a JMP to
// shorten, so a far jump stays a JMP.)
//
// What it doesn't do: the table of a CASEL (PL/I's GOTO to an element of a
// label array) holds word distances too, and one whose targets are more than
// 32,767 bytes from the table still doesn't assemble.
func Far(c *Code) {
	for farRound(c) {
	}
}

// farRound makes a JMP of each BRW that doesn't reach its label by the bounds
// as they are now, and reports whether there was one.
func farRound(c *Code) bool {
	start := make([]int, len(c.Items))
	end := make([]int, len(c.Items))
	labels := map[string]int{}
	at := 0

	for i, it := range c.Items {
		start[i] = at
		at += c.Bound(it)
		end[i] = at

		if it.Kind == Label {
			labels[it.Name] = i
		}
	}

	// A routine no longer than a BRW reaches has none that doesn't.
	if at <= 32767 {
		return false
	}

	changed := false

	for i, it := range c.Items {
		if it.Kind != Instruction || it.Opcode != "BRW" {
			continue
		}

		// A branch's distance is from the end of the branch to its label.
		target, ok := labels[it.Operands[0]]
		if !ok || it.Fits(start[target]-end[i]) {
			continue
		}

		it.Opcode = "JMP"
		it.Operands = []string{"L^" + it.Operands[0]}
		changed = true
	}

	return changed
}
