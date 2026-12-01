package strfn

import "testing"

// TestManualExamples checks each function against the 1983 manual's own
// examples in 19.2 and 12.5 (worked by hand there), and its edge cases.
func TestManualExamples(t *testing.T) {
	t.Parallel()

	checks := []struct {
		name      string
		got, want any
	}{
		// INDEX: "RESULT equals 4" twice; null arguments give 0.
		{"INDEX(ABCDEF,DEF)", Index("ABCDEF", "DEF"), int64(4)},
		{"INDEX(SHARP FORTUNE,R)", Index("SHARP FORTUNE", "R"), int64(4)},
		{"INDEX(,A)", Index("", "A"), int64(0)},
		{"INDEX(A,)", Index("A", ""), int64(0)},
		{"INDEX(ABC,X)", Index("ABC", "X"), int64(0)},
		// SEARCH: 4, 1, and 5 in its three examples.
		{"SEARCH(ST2,FIND)", Search("ABCDEFGHIJ", Pad("FIND", 13, ' ')), int64(4)},
		{"SEARCH(ABSCAM,ST2)", Search(Pad("ABSCAM", 13, ' '), "ABCDEFGHIJ"), int64(1)},
		{"SEARCH(ST2,JEEPERS)", Search("ABCDEFGHIJ", Pad("JEEPERS", 13, ' ')), int64(5)},
		{"SEARCH(ABC,XYZ)", Search("ABC", "XYZ"), int64(0)},
		// VERIFY: 13 for the first nonalphabetic character, 0 when all are.
		{"VERIFY", Verify("HOW MUCH IS 1 PLUS 2", "ABCDEFGHIJKLMNOPQRSTUVWXYZ "), int64(13)},
		{"VERIFY all", Verify("ALL LETTERS", "ABCDEFGHIJKLMNOPQRSTUVWXYZ "), int64(0)},
		// COPY('12',3) is '121212'.
		{"COPY", Copy("12", 3), "121212"},
		{"COPY 0", Copy("12", 0), ""},
		// TRANSLATE's three examples.
		{"TRANSLATE blank", Translate("1 2", "0", " ", true), "102"},
		{"TRANSLATE F", Translate("BFFLZFBUB", "E", "F", true), "BEELZEBUB"},
		{"TRANSLATE padded", Translate("ABC", "X", "AB", true), "X C"},
		{"TRANSLATE leftmost", Translate("A", "12", "AA", true), "1"},
		{"TRANSLATE collate", Translate("AB", "", "", false), "  "},
		// TRIM: blanks from both ends; other characters; a null set.
		{"TRIM", Trim("  AB C  ", " ", " "), "AB C"},
		{"TRIM sets", Trim("*-AB-*", "*", "-*"), "-AB"},
		{"TRIM null", Trim(" A ", "", ""), " A "},
		// SUBSTR: 12.5's ISAK DINESEN, a null result at the end.
		{"SUBSTR", Substr("ISAK DINESEN", 6, -1), "DINESEN"},
		{"SUBSTR null", Substr("ABC", 4, 0), ""},
		{"SubstrOK end", SubstrOK(3, 4, 0), true},
		{"SubstrOK past", SubstrOK(3, 4, 1), false},
		{"SubstrOK zero", SubstrOK(3, 0, 1), false},
		// Comparison padded with blanks, unsigned.
		{"Compare padded", Compare("AB", "AB  ", ' '), 0},
		{"Compare blank", Compare("AB", "ABC", ' '), -1},
		{"Compare unsigned", Compare("\xFF", "A", ' '), 1},
		{"Pad", Pad("ABCDEF", 4, ' '), "ABCD"},
		{"CopyOK", CopyOK(2, 16384), false},
		{"Collate", len(Collate()), 256},
	}

	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %#v, want %#v", c.name, c.got, c.want)
		}
	}
}

// TestBits checks the bit-string operators' folding: ^ of each bit, and &
// and | with the shorter operand padded with zeros on the right (IBM's
// rule, Phase 124's A.4), worked by hand.
func TestBits(t *testing.T) {
	t.Parallel()

	checks := []struct{ name, got, want string }{
		{"^'0011'B", ComplementBits("0011"), "1100"},
		{"^''B", ComplementBits(""), ""},
		{"'1100'B & '1010'B", CombineBits("1100", "1010", false), "1000"},
		{"'1100'B | '1010'B", CombineBits("1100", "1010", true), "1110"},
		{"'11'B & '1111'B", CombineBits("11", "1111", false), "1100"},
		{"'1'B | '0001'B", CombineBits("1", "0001", true), "1001"},
		{"''B | '01'B", CombineBits("", "01", true), "01"},
	}

	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}

	// Bit strings compare as characters, the shorter padded with zeros:
	// '10'B = '1'B, '11'B > '1'B, and '01'B < '1'B.
	if Compare("10", "1", '0') != 0 || Compare("11", "1", '0') != 1 || Compare("01", "1", '0') != -1 {
		t.Error("Compare of bit strings")
	}
}
