package macgen

import (
	"strconv"
	"strings"
)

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
// # A CASEL's table
//
// PL/I's GOTO to an element of a label array is a CASEL, which goes through
// a table of word distances, each from the table's start to a target:
//
//	        CASEL   R0,#1,#2
//	T.$9:   .WORD   T.$3-T.$9,T.$4-T.$9,T.$5-T.$9
//	        BRW     T.$6                the default
//
// A target more than 32,767 bytes from the table doesn't fit its word. The
// table then names a JMP put just after it, which goes the rest of the way:
//
//	T.$9:   .WORD   30000$-T.$9,T.$4-T.$9,T.$5-T.$9
//	        BRW     T.$6
//	30000$: JMP     L^T.$3
//
// (Where the default isn't a branch but the code after the table, as
// /OPTIMIZE may lay it out, a BRW around the JMPs goes before them.)
//
// The JMP's label is one of MACRO's local labels, n$, which belongs to the
// stretch of code between two ordinary labels: here the one that begins at
// the table's own. Each has its own number, from 30000 up (the compilers'
// own code uses none).
func Far(c *Code) {
	for farRound(c) {
	}
}

// firstLocal is the first number Far gives a local label.
const firstLocal = 30000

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

	// The tables (the file's comment, "A CASEL's table"). stops are the
	// JMPs to add, each list after the item it is listed under: a label
	// and its JMP for each far target. around is, for a table whose
	// default isn't a branch but the code that follows the table, the
	// local label after the JMPs that a branch before them goes to.
	stops := map[*Item][]*Item{}
	around := map[*Item]string{}
	next := firstLocal

	for _, it := range c.Items {
		if it.Kind == Label && strings.HasSuffix(it.Name, "$") {
			if n, err := strconv.Atoi(strings.TrimSuffix(it.Name, "$")); err == nil && n >= next {
				next = n + 1
			}
		}
	}

	local := func() string {
		next++

		return strconv.Itoa(next-1) + "$"
	}

	for i, it := range c.Items {
		if it.Kind != Instruction || it.Opcode != ".WORD" {
			continue
		}

		// Where the JMPs go: after the branch to the default, which
		// follows the table's last line; or, if what follows is the
		// default's own code, after that last line, with a branch
		// around them.
		last := i
		for last+1 < len(c.Items) && c.Items[last+1].Kind == Instruction && c.Items[last+1].Opcode == ".WORD" {
			last++
		}

		anchor, jumps := c.Items[last], false

		if last+1 < len(c.Items) {
			if after := c.Items[last+1]; after.Kind == Instruction && (after.Opcode == "BRW" || after.Opcode == "JMP") {
				anchor, jumps = after, true
			}
		}

		// made are the JMPs this table has been given already (by its
		// lines before this one), by their targets: each is a label
		// and then its JMP.
		made := map[string]string{}

		for j := 0; j+1 < len(stops[anchor]); j += 2 {
			made[strings.TrimPrefix(stops[anchor][j+1].Operands[0], "L^")] = stops[anchor][j].Name
		}

		for k, operand := range it.Operands {
			values := strings.Split(operand, ",")

			for v, value := range values {
				// A value is target-table.
				target, table, ok := strings.Cut(value, "-")
				if !ok {
					continue
				}

				to, okTo := labels[target]
				from, okFrom := labels[table]

				if d := start[to] - start[from]; !okTo || !okFrom || (d >= -32768 && d <= 32767) {
					continue
				}

				name := made[target]
				if name == "" {
					name = local()
					made[target] = name

					stops[anchor] = append(stops[anchor],
						&Item{Kind: Label, Name: name},
						&Item{Kind: Instruction, Opcode: "JMP", Operands: []string{"L^" + target}, Comment: "a label array's element, too far for its table"})

					if !jumps && around[anchor] == "" {
						around[anchor] = local()
					}
				}

				values[v] = name + "-" + table
				changed = true
			}

			it.Operands[k] = strings.Join(values, ",")
		}
	}

	if len(stops) > 0 {
		items := make([]*Item, 0, len(c.Items)+2*len(stops))

		for _, it := range c.Items {
			items = append(items, it)

			if len(stops[it]) == 0 {
				continue
			}

			if skip := around[it]; skip != "" {
				items = append(items, &Item{Kind: Instruction, Opcode: "BRW", Operands: []string{skip}, Comment: "an element past the table's: what follows"})
				items = append(items, stops[it]...)
				items = append(items, &Item{Kind: Label, Name: skip})
			} else {
				items = append(items, stops[it]...)
			}
		}

		c.Items = items
	}

	return changed
}
