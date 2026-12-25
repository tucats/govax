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

// TestInlineMarks holds the comments that bracket code expanded in line and
// the names of the records made from them: each read back as written, and
// nothing else taken for one.
func TestInlineMarks(t *testing.T) {
	routine, line, end, ok := InlineComment(InlineBegin("MAIN.OUTER.BEGIN$21", 34))
	if !ok || end || routine != "MAIN.OUTER.BEGIN$21" || line != 34 {
		t.Errorf("InlineComment(InlineBegin) = %q, %d, %v, %v", routine, line, end, ok)
	}

	// The line isn't always known.
	if routine, line, end, ok = InlineComment(InlineBegin("SQ", 0) + " \t"); !ok || end || routine != "SQ" || line != 0 {
		t.Errorf("with no line and blanks after: %q, %d, %v, %v", routine, line, end, ok)
	}

	if _, _, end, ok = InlineComment(InlineEnd()); !ok || !end {
		t.Errorf("InlineComment(InlineEnd) = %v, %v", end, ok)
	}

	for _, record := range []string{
		";   12      I = I + 1;",
		RepeatLine(12),
		PLIMarker,
		inlineMark,
		inlineMark + "SQ",
		inlineMark + "SQ twelve",
		inlineMark + " 12",
		"\tMOVL\t#1,R0",
	} {
		if _, _, _, ok := InlineComment(record); ok {
			t.Errorf("%q is taken for a mark", record)
		}
	}

	name := InlineRecordName("BEGIN%21", 34)
	if name != "BEGIN%21%INLINE%34" {
		t.Errorf("InlineRecordName = %q", name)
	}

	if routine, line, ok := InlineName(name); !ok || routine != "BEGIN%21" || line != 34 {
		t.Errorf("InlineName(%q) = %q, %d, %v", name, routine, line, ok)
	}

	for _, other := range []string{"SQ", "BEGIN%21", "%INLINE%3", "SQ%INLINE%", "SQ%INLINE%X", InlineEndName} {
		if _, _, ok := InlineName(other); ok {
			t.Errorf("InlineName(%q): taken for a mark's name", other)
		}
	}
}
