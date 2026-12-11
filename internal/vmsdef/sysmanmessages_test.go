package vmsdef

import "testing"

// TestSysmanNOOPER: NOOPER is the condition VMS 7.1 left in $STATUS after
// TESTER's RUN SYSMAN, %X12A98644, the inhibit bit taken off
// (testdata/dq164).
func TestSysmanNOOPER(t *testing.T) {
	if got, ok := UtilityCode("SYSMAN", "NOOPER"); !ok || got != 0x02A98644 {
		t.Errorf("NOOPER is %#08x, want 0x02a98644", got)
	}
}

// TestUtilityMessages: each message is found by its code, under its own
// facility's name, and no two share a code.
func TestUtilityMessages(t *testing.T) {
	seen := map[uint32]string{}

	for _, f := range utilityFacilities {
		for _, m := range f.messages {
			code, ok := UtilityCode(f.name, m.ident)
			if !ok {
				t.Fatalf("%s-%s has no code", f.name, m.ident)
			}

			if other, dup := seen[code]; dup {
				t.Errorf("%s-%s and %s share %#08x", f.name, m.ident, other, code)
			}

			seen[code] = f.name + "-" + m.ident

			got, ok := LookupMessage(code)
			if !ok || got.Facility != f.name || got.Ident != m.ident || got.Text != m.text {
				t.Errorf("LookupMessage(%#08x) = %+v, %v; want %s-%s", code, got, ok, f.name, m.ident)
			}
		}
	}

	if code, _ := UtilityCode("SMI", "INVUIC"); code&7 != 2 {
		t.Errorf("INVUIC's severity is %d, want E", code&7)
	}
}
