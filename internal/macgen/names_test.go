package macgen

import "testing"

// TestNames checks the symbol rule: PREFIX.NAME, and a numbered form, counted
// through the module, past 31 characters.
func TestNames(t *testing.T) {
	var n Names

	sq := n.Routine("SQUARES")
	if got := sq.Symbol("I"); got != "SQUARES.I" {
		t.Errorf("Symbol(I) = %q", got)
	}

	long := n.Routine("A_VERY_LONG_ROUTINE_NAME")
	if got := long.Symbol("COUNTER_OF_THINGS"); got != "A_VERY_LONG_ROUTINE_NAME.$N1" {
		t.Errorf("long symbol = %q", got)
	}

	if got := long.Symbol("COUNTER_OF_THINGS"); got != "A_VERY_LONG_ROUTINE_NAME.$N1" {
		t.Errorf("the same name again = %q", got)
	}

	if got := sq.Symbol("ANOTHER_NAME_LONG_ENOUGH"); got != "SQUARES.$N2" {
		t.Errorf("second long symbol = %q", got)
	}

	if n.Routine("SQUARES") != sq {
		t.Error("Routine made a second namer for one prefix")
	}

	if got := long.Long(); len(got) != 1 || got[0] != "COUNTER_OF_THINGS" {
		t.Errorf("Long() = %v", got)
	}
}
