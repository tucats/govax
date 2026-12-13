package machine

import (
	"testing"

	"github.com/tucats/govax/internal/vmsimage"
)

// TestIdentMatches: the match control a program's image recorded for a
// shareable image decides whether the image it finds will do. ALWAYS
// takes any image, whatever its control (a program govax's LINK linked
// against HFSRTL before HFSRTL.EXE existed, at 0,0 ALWAYS, runs against
// HFSRTL.EXE's 1,1 LEQUAL); EQUAL and LEQUAL need the same control.
func TestIdentMatches(t *testing.T) {
	t.Parallel()

	isd := func(match int, ident uint32) *ISD {
		return &ISD{Flags: uint32(match) << vmsimage.ISDMatchBit, SectionID: ident}
	}
	icb := func(match int, ident uint32) *ICB { return &ICB{Match: match, Ident: ident} }

	cases := []struct {
		name   string
		linked *ISD
		image  *ICB
		want   bool
	}{
		{"ALWAYS, any image", isd(matchAlways, 0), icb(matchLEQ, 1<<24|1), true},
		{"LEQUAL, a later minor", isd(matchLEQ, 1<<24|1), icb(matchLEQ, 1<<24|2), true},
		{"LEQUAL, an earlier minor", isd(matchLEQ, 1<<24|2), icb(matchLEQ, 1<<24|1), false},
		{"LEQUAL, another major", isd(matchLEQ, 1<<24|1), icb(matchLEQ, 2<<24|1), false},
		{"LEQUAL against EQUAL", isd(matchLEQ, 1<<24|1), icb(matchEqual, 1<<24|1), false},
		{"EQUAL, the same", isd(matchEqual, 1<<24|1), icb(matchEqual, 1<<24|1), true},
		{"EQUAL, another", isd(matchEqual, 1<<24|1), icb(matchEqual, 1<<24|2), false},
	}

	for _, c := range cases {
		if got := identMatches(c.linked, c.image); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
