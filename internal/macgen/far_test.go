package macgen

import (
	"strings"
	"testing"
)

// branchesOf are the routine's jumps, in order: each BRW's or JMP's opcode
// and operand.
func branchesOf(c *Code) []string {
	var out []string

	for _, it := range c.Items {
		if it.Kind == Instruction && (it.Opcode == "BRW" || it.Opcode == "JMP") {
			out = append(out, it.Opcode+" "+it.Operands[0])
		}
	}

	return out
}

// TestFar checks which of a routine's BRWs Far makes JMPs: none in a
// routine a BRW reaches all of; in a longer one, those whose label is, or
// might be, farther than 32,767 bytes, either way, and not the near ones.
func TestFar(t *testing.T) {
	t.Parallel()

	equal := func(got, want []string) bool {
		if len(got) != len(want) {
			return false
		}

		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}

		return true
	}

	// A routine just short enough: both branches reach.
	c := listing("T.$1:", "BRW T.$2", "FILL 32000", "T.$2:", "BRW T.$1")
	Far(c)

	if got, want := branchesOf(c), []string{"BRW T.$2", "BRW T.$1"}; !equal(got, want) {
		t.Errorf("a short routine: %v, want %v", got, want)
	}

	// A long one: the jump over the long part and the one back are JMPs;
	// the jump over the short part, and the one back over it, are not.
	c = listing(
		"T.$1:", "BRW T.$2", "FILL 40000", "T.$2:", "BRW T.$1",
		"T.$3:", "BRW T.$4", "FILL 1000", "T.$4:", "BRW T.$3",
	)
	Far(c)

	want := []string{"JMP L^T.$2", "JMP L^T.$1", "BRW T.$4", "BRW T.$3"}
	if got := branchesOf(c); !equal(got, want) {
		t.Errorf("a long routine: %v, want %v", got, want)
	}

	// A BRW that reaches until others before its label become JMPs, each
	// three bytes longer: the pass goes round again and finds it.
	c = listing(
		"T.$1:", "BRW T.$2", "FILL 32758", "BRW T.$9", "BRW T.$9", "T.$2:",
		"FILL 40000", "T.$9:",
	)
	Far(c)

	want = []string{"JMP L^T.$2", "JMP L^T.$9", "JMP L^T.$9"}
	if got := branchesOf(c); !equal(got, want) {
		t.Errorf("a branch put out of reach by the others: %v, want %v", got, want)
	}

	// Branches leaves a JMP alone, and the label it goes to: a conditional
	// branch round a far jump stays one, and nothing is taken for
	// unreachable that the JMP reaches.
	c = listing("T.$1:", "BEQL T.$5", "BRW T.$2", "T.$5:", "FILL 40000", "T.$2:", "TSTL R0", "BRW T.$1")
	Far(c)
	Branches(c)

	want = []string{"JMP L^T.$2", "JMP L^T.$1"}
	if got := branchesOf(c); !equal(got, want) {
		t.Errorf("after Branches: %v, want %v", got, want)
	}

	if n := len(c.Items); n != 20000+7 {
		t.Errorf("after Branches: %d items, want all %d", n, 20000+7)
	}

	if err := c.Check(); err != nil {
		t.Error(err)
	}
}

// TestFarTable checks a CASEL's table: a target too far from the table
// for a word's distance is reached through a JMP put after the table,
// one for each such target however many entries name it; a near target's
// entry is left; and a table of a short routine is left whole.
func TestFarTable(t *testing.T) {
	t.Parallel()

	table := func(c *Code) (words, jumps []string) {
		for _, it := range c.Items {
			switch {
			case it.Kind == Instruction && it.Opcode == ".WORD":
				words = append(words, strings.Join(it.Operands, ","))
			case it.Kind == Instruction && it.Opcode == "JMP":
				jumps = append(jumps, it.Operands[0])
			case it.Kind == Label && strings.HasSuffix(it.Name, "$"):
				jumps = append(jumps, it.Name+":")
			}
		}

		return words, jumps
	}

	// Short: nothing changes.
	c := listing(
		"CASEL R0,#1,#2", "T.$9:", ".WORD T.$3-T.$9,T.$4-T.$9", ".WORD T.$3-T.$9", "BRW T.$5",
		"T.$3:", "FILL 1000", "T.$4:", "T.$5:",
	)
	Far(c)

	if words, jumps := table(c); strings.Join(words, " ") != "T.$3-T.$9,T.$4-T.$9 T.$3-T.$9" || len(jumps) != 0 {
		t.Errorf("a short routine: the table is %q with %q", words, jumps)
	}

	// T.$4 and T.$5 are 40,000 bytes on; T.$3 is at hand. T.$4 is named
	// by two entries, on two lines, and has one JMP.
	c = listing(
		"CASEL R0,#1,#3", "T.$9:", ".WORD T.$3-T.$9,T.$4-T.$9", ".WORD T.$4-T.$9,T.$5-T.$9", "BRW T.$5",
		"T.$3:", "FILL 40000", "T.$4:", "T.$5:",
	)
	Far(c)

	words, jumps := table(c)

	if got, want := strings.Join(words, " "), "T.$3-T.$9,30000$-T.$9 30000$-T.$9,30001$-T.$9"; got != want {
		t.Errorf("a long routine: the table is %q, want %q", got, want)
	}

	// The default's branch, too far itself, is a JMP; then the two.
	if got, want := strings.Join(jumps, " "), "L^T.$5 30000$: L^T.$4 30001$: L^T.$5"; got != want {
		t.Errorf("a long routine: after the table %q, want %q", got, want)
	}

	if err := c.Check(); err != nil {
		t.Error(err)
	}

	// Again changes nothing: the entries reach their JMPs.
	before := len(c.Items)
	Far(c)

	if len(c.Items) != before {
		t.Errorf("a second Far added %d items", len(c.Items)-before)
	}

	// The default's own code after the table, not a branch to it: a BRW
	// around the JMP, to a label after it.
	c = listing(
		"CASEL R0,#1,#1", "T.$9:", ".WORD T.$3-T.$9,T.$4-T.$9", "CLRL R1",
		"T.$3:", "FILL 40000", "T.$4:",
	)
	Far(c)

	var got []string

	for i, it := range c.Items {
		if it.Kind == Instruction && it.Opcode == ".WORD" {
			for _, next := range c.Items[i : i+6] {
				switch next.Kind {
				case Label:
					got = append(got, next.Name+":")
				default:
					got = append(got, strings.TrimSpace(next.Opcode+" "+strings.Join(next.Operands, ",")))
				}
			}
		}
	}

	want := ".WORD T.$3-T.$9,30000$-T.$9|BRW 30001$|30000$:|JMP L^T.$4|30001$:|CLRL R1"
	if strings.Join(got, "|") != want {
		t.Errorf("a table with its default after it: %q, want %q", strings.Join(got, "|"), want)
	}

	if err := c.Check(); err != nil {
		t.Error(err)
	}
}
