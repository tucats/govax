package debugger_test

import (
	"strings"
	"testing"
)

// TestSectionTooLarge holds the debugger to docs/SECURITY.md's S2-6: a section
// naming more elements than the debugger holds at once is INSVIRMEM, said at
// once, not a list built element by element. An assumed-size array's last
// dimension has no upper bound to check a subscript against, so a typed one
// can be anything; so can the product of several dimensions.
func TestSectionTooLarge(t *testing.T) {
	c := fortranDebugSession(t, "NEST")

	dispatch(t, c, "SET RADIX DECIMAL")

	for _, line := range []string{
		"EXAMINE SUB.ASSUME(2,1:2000000000)",
		"EXAMINE SUB.ASSUME(2,-2000000000:2000000000)",
	} {
		if _, err := sayErr(c, line); err == nil || !strings.Contains(err.Error(), "insufficient virtual memory") {
			t.Errorf("%s: %v", line, err)
		}
	}

	// A section that's merely long still lists (the assumed-size dimension's
	// elements past the caller's array are whatever memory holds).
	if _, err := sayErr(c, "EXAMINE SUB.ASSUME(2,1:3)"); err != nil {
		t.Errorf("a short section: %v", err)
	}
}
