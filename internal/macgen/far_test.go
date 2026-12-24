package macgen

import "testing"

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
