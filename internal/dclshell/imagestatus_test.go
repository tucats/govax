package dclshell

import "testing"

// TestImageStatus holds imageStatus to what VMS 7.1's DCL left in
// $STATUS after an image exited with each of these statuses
// (testdata/svc211's X cases).
func TestImageStatus(t *testing.T) {
	for _, tc := range []struct{ exit, want uint32 }{
		{0x00000000, 0x00000000},
		{0x00000001, 0x00000001},
		{0x00000002, 0x00000002},
		{0x00000004, 0x00000004},
		{0x0000002C, 0x0000002C},
		{0x00038004, 0x00038004},
		{0x10000004, 0x10000004},
		{0x1000002C, 0x1000002C},
		{0x20000004, 0x20000004},
		{0x40000004, 0x40000004},
		{0x08000004, 0x08000004},
		{0x0FFFFFFC, 0x0FFFFFFC},
		{0x0FFFFFFF, 0x0FFFFFFF},
		{0x7FFFFFFF, 0x7FFFFFFF},
		// Bit 31 set: the negative of one of DCL's message numbers.
		{0x80000004, 0xFFFFFFF0},
		{0xF0000004, 0x3FFFFFF0},
		{0x80000000, 0x00038000},
		{0xFFFF8004, 0x0003FFF0},
		{0xFFFFFFF8, 0x00038020},
		{0xFFFFFFFC, 0x00038010},
		{0xFFFFFFFE, 0x00038008},
		{0xFFFFFFFF, 0x00038004},
	} {
		if got := imageStatus(tc.exit); got != tc.want {
			t.Errorf("imageStatus(%08X) = %08X, want %08X", tc.exit, got, tc.want)
		}
	}
}
