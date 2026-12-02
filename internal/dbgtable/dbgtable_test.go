package dbgtable

import "testing"

// TestPLILine holds the forms a PL/I program's MACRO file gives a line in: a
// source line's comment, an included line's with its depth, a repeat mark;
// and what isn't one.
func TestPLILine(t *testing.T) {
	for _, tc := range []struct {
		record string
		want   int
		ok     bool
	}{
		{";   12      I = I + 1;", 12, true},
		{";1  13      DECLARE X FIXED;", 13, true},
		{";2 104  X", 104, true},
		{";   12=", 12, true},
		{RepeatLine(7), 7, true},
		{RepeatLine(123456), 123456, true},
		{";    -  continued text", 0, false},
		{"; Storage map for MAIN", 0, false},
		{";    8", 0, false}, // a blank line: no text, no code follows it
		{"\tMOVL\t#1,R0", 0, false},
		{";", 0, false},
		{";=", 0, false},
	} {
		got, ok := PLILine(tc.record)
		if got != tc.want || ok != tc.ok {
			t.Errorf("PLILine(%q) = %d, %v; want %d, %v", tc.record, got, ok, tc.want, tc.ok)
		}
	}

	if got := RepeatLine(12); got != ";   12=" {
		t.Errorf("RepeatLine(12) = %q", got)
	}
}

// TestPLIRoutine holds the names a traceback gives PL/I's routines.
func TestPLIRoutine(t *testing.T) {
	for name, want := range map[string]string{
		"MAIN":                     "MAIN",
		"MAIN.OUTER":               "OUTER",
		"MAIN.OUTER.BEGIN$21":      "BEGIN%21",
		"MAIN.ON$12":               "BEGIN%12",
		"MAIN.BEGIN$13.ON$14":      "BEGIN%14",
		"MAIN.BEGIN$X":             "BEGIN$X", // not a block's name
		"MAIN.ON$":                 "ON$",
		"MAIN.ONE$1X":              "ONE$1X",
		"FIRST_PROC.$DOLLAR$NAMES": "$DOLLAR$NAMES",
	} {
		if got := PLIRoutine(name); got != want {
			t.Errorf("PLIRoutine(%q) = %q, want %q", name, got, want)
		}
	}
}
