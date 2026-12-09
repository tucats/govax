package librtl

import (
	"bytes"
	"strings"
	"testing"
)

// The Tier D routines' cases VMS's probes didn't reach
// (tierd_oracle_test.go holds the rest to VMS 7.1's output).

// TestFTOFUnprobed: CVT$FTOF's choices the probe didn't settle.
func TestFTOFUnprobed(t *testing.T) {
	report := ftofReportAll

	sInf := []byte{0x00, 0x00, 0x80, 0x7F} // IEEE S +infinity, as memory holds it
	fOne := []byte{0x80, 0x40, 0x00, 0x00} // F 1.0

	for _, c := range []struct {
		name                     string
		in                       []byte
		inType, outType, options uint32
		wantMask                 uint32
		wantOut                  []byte
	}{
		// Both type codes bad: both bits, nothing stored.
		{"two bad types", fOne, 99, 99, 0, ftofInvalidInput | ftofInvalidOutput, nil},
		// An infinity to IEEE T stays one.
		{"infinity to T", sInf, 4, 5, report, ftofInfinite, []byte{0, 0, 0, 0, 0, 0, 0xF0, 0x7F}},
		// ... or is the largest T with FORCE_INF_TO_MAX_FLOAT.
		{"infinity to T, max", sInf, 4, 5, report | ftofInfToMax, ftofInexact,
			[]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xEF, 0x7F}},
		// FORCE_ALL_SPECIAL_VALUES includes FORCE_INF_TO_MAX_FLOAT.
		{"infinity to T, all", sInf, 4, 5, report | ftofForceAll, ftofInexact,
			[]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xEF, 0x7F}},
		// Code 7 is IBM long, 8 bytes: 1.0 is 41 10 00 00 00 00 00 00.
		{"F to IBM long", fOne, 0, 7, 0, 0, []byte{0x41, 0x10, 0, 0, 0, 0, 0, 0}},
		// Big-endian IEEE S in, F out.
		{"big-endian S", []byte{0x3F, 0x80, 0, 0}, 10, 0, report, 0, fOne},
	} {
		mask, out := convertFTOF(c.in, c.inType, c.outType, c.options)
		if mask != c.wantMask || !bytes.Equal(out, c.wantOut) {
			t.Errorf("%s: mask %#x, out % X; want %#x, % X", c.name, mask, out, c.wantMask, c.wantOut)
		}
	}
}

// TestDivPKReservedPrecision: a precision past 31 signals SS$_ROPRAND,
// with nothing stored. (This fixture has no SYS$SRCHANDLER stub to signal
// through, so the signal fails with an error, as in
// TestBitFieldReservedOperand.)
func TestDivPKReservedPrecision(t *testing.T) {
	env := fixture(t)
	a := newArena(t, env)

	quotient := a.long(0x55555555)

	_, err := shim(t, env, "OTS$DIV_PK_LONG")(env, []uint32{a.long(0x0C), a.long(0x1C), 1, quotient, 32, 0, 0})
	if err == nil || !strings.Contains(err.Error(), "signal") {
		t.Errorf("err = %v, want a signal", err)
	}

	if got := longword(t, env, quotient); got != 0x55555555 {
		t.Errorf("quotient %#x written", got)
	}
}
