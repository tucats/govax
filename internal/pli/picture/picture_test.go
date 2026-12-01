package picture

import (
	"math/big"
	"testing"
)

// value is the integer a FIXED DECIMAL(p,q) holds for the decimal text s,
// at scale q.
func value(t *testing.T, s string, q int) *big.Int {
	t.Helper()

	r, ok := new(big.Rat).SetString(s)
	if !ok {
		t.Fatalf("bad value %q", s)
	}

	r.Mul(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(q)), nil)))

	return new(big.Int).Quo(r.Num(), r.Denom())
}

// TestManualExamples holds Edit to the 1983 manual's pictures (8.2.4.1,
// 8.2.4.4, 19.2), as the survey's A.6.2 works them, and to Table 8-4's
// rules worked by hand.
func TestManualExamples(t *testing.T) {
	t.Parallel()

	tests := []struct {
		picture string
		p, q    int
		value   string
		want    string
	}{
		{"$99999V.99DB", 7, 2, "12003.00", "$12003.00  "},
		{"$99999V.99DB", 7, 2, "-12003.00", "$12003.00DB"},
		{"$$9V.99", 4, 2, ".98", " $0.98"},
		{"$$9V.99", 4, 2, "98", "$98.00"},
		{"$$9.99", 4, 0, "0", " $0.00"},
		{"$$9.99", 4, 0, "98", " $0.98"},
		{"ZZZV.ZZ", 5, 2, ".02", "   .02"},
		{"ZZZV.ZZ", 5, 2, "0", "      "},
		{"ZZZ.VZZ", 5, 2, ".02", "    02"},
		{"$$$$$$V.$$", 7, 2, "15000.50", "$15000.50"},
		{"$$$$$$V.$$", 7, 2, "0", "         "},
		{"(5)9", 5, 0, "42", "00042"},
		{"ZZZ9", 4, 0, "0", "   0"},
		{"ZZZ9", 4, 0, "-0", "   0"},
		{"***9.V99", 6, 2, "12.5", "**12.50"},
		{"$$,$$9", 4, 0, "1234", "$1,234"},
		{"$$,$$9", 4, 0, "34", "   $34"},
		{"S999", 3, 0, "-5", "-005"},
		{"S999", 3, 0, "5", "+005"},
		{"+ZZ9", 3, 0, "-5", "   5"},
		{"-ZZ9", 3, 0, "-5", "-  5"},
		{"ZZ9-", 3, 0, "5", "  5 "},
		{"---9", 3, 0, "-5", "  -5"},
		{"---9", 3, 0, "5", "   5"},
		{"99T", 3, 0, "-123", "12L"},
		{"99T", 3, 0, "120", "12{"},
		{"99I", 3, 0, "-123", "123"},
		{"99R", 3, 0, "123", "123"},
		{"99R", 3, 0, "-120", "12}"},
		{"Y9Y", 3, 0, "100", "10 "},
		{"Y9Y", 3, 0, "7", " 07"},
		{"Y9Y", 3, 0, "5", " 05"},
		{"99/99/99", 6, 0, "113026", "11/30/26"},
		{"99B99", 4, 0, "1234", "12 34"},
		{"99cr", 2, 0, "-7", "07cr"},
		{"Z,ZZ9", 4, 0, "7", "    7"},
	}

	for _, tt := range tests {
		pic, err := Parse(tt.picture)
		if err != nil {
			t.Errorf("Parse(%q): %v", tt.picture, err)

			continue
		}

		if pic.Precision != tt.p || pic.Scale != tt.q {
			t.Errorf("Parse(%q) is (%d,%d), want (%d,%d)", tt.picture, pic.Precision, pic.Scale, tt.p, tt.q)
		}

		got, editErr := pic.Edit(value(t, tt.value, pic.Scale))
		if editErr != nil || got != tt.want {
			t.Errorf("%q of %s = %q, %v; want %q", tt.picture, tt.value, got, editErr, tt.want)

			continue
		}

		if pic.Length != len(got) {
			t.Errorf("%q: Length %d, edited %d", tt.picture, pic.Length, len(got))
		}

		// What a picture edits, it extracts.
		v, ok := pic.Extract(got)
		if want := value(t, tt.value, pic.Scale); !ok || v.Cmp(want) != 0 && !(want.Sign() == 0 && v.Sign() == 0) {
			t.Errorf("%q: Extract(%q) = %v, %v; want %v", tt.picture, got, v, ok, want)
		}
	}
}

// TestRules holds Parse to 8.2.4.4's rules: each picture breaks one.
func TestRules(t *testing.T) {
	t.Parallel()

	tests := []struct{ picture, ident string }{
		{"99$99", "BADPICTURE"},   // a single $ among the digits
		{"9Z", "BADPICTURE"},      // Z right of 9
		{"Z*9", "BADPICTURE"},     // Z and *
		{"99V9V9", "BADPICTURE"},  // two V's
		{"S99-", "DUPSIGN"},       // two signs
		{"99TR", "DUPSIGN"},       // T and R
		{"S99CR", "DUPSIGN"},      // S and CR
		{"9CR9", "BADPICTURE"},    // CR before a digit
		{"$$9$$", "BADPICTURE"},   // a digit inside the drifting string
		{"9$$$", "BADPICTURE"},    // a digit left of the drifting string
		{"ZZV.99Z", "BADPICTURE"}, // right of V, Z not every digit
		{"$$", "BADPICTURE"},      // hmm: one digit position, so valid? see below
		{"VV", "BADPICTURE"},      // two V's
		{"Q9", "BADPICTURE"},      // no such character
		{"(0)9", "BADPICTURE"},    // a zero iteration factor
		{"(32)9", "BADPICTURE"},   // 32 digits
		{"$$++9", "BADPICTURE"},   // two drifting strings
		{"", "BADPICTURE"},
		{"...", "BADPICTURE"}, // no digit position
	}

	for _, tt := range tests {
		_, err := Parse(tt.picture)

		switch {
		case tt.picture == "$$":
			if err != nil {
				t.Errorf("Parse(%q): %v, want a picture of one digit", tt.picture, err)
			}
		case err == nil:
			t.Errorf("Parse(%q) accepted it, want %s", tt.picture, tt.ident)
		case err.Ident != tt.ident:
			t.Errorf("Parse(%q): %v, want %s", tt.picture, err, tt.ident)
		}
	}
}

// TestValid holds Extract to VALID's rule: characters the picture can make
// and no others (19.2's VALP).
func TestValid(t *testing.T) {
	t.Parallel()

	pic, err := Parse("$$$$$$V.$$")
	if err != nil {
		t.Fatal(err)
	}

	for text, ok := range map[string]bool{
		"$15000.50": true, "  $100.00": true, "    $1.05": true, "     $.05": true,
		"50000.50 ": false, "$15000,50": false, " $15000.5": false, "$1500a.50": false,
	} {
		if _, got := pic.Extract(text); got != ok {
			t.Errorf("Extract(%q) ok = %v, want %v", text, got, ok)
		}
	}

	if _, err := pic.Edit(big.NewInt(-1)); err != ErrUnsigned {
		t.Errorf("Edit(-1) of an unsigned picture: %v", err)
	}

	if _, err := pic.Edit(big.NewInt(100000000)); err != ErrOverflow {
		t.Errorf("Edit of nine digits: %v", err)
	}
}
