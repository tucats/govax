package vaxfloat

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"math/big"
	"math/rand"
	"testing"
)

// TestIEEEAgainstGo holds IEEE S and T to Go's float32 and float64, which are
// those formats: random bit patterns (normals, denormals, zeros, infinities,
// NaNs) unpack to the value Go gives them, and every finite value packs back
// to its bits; float64 values round to float32 as Go rounds them (to nearest,
// ties to even).
func TestIEEEAgainstGo(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewSource(114))

	for i := range 20000 {
		u := rng.Uint64()
		if i%4 == 0 {
			u &^= 0x7FF0000000000000 // a denormal or zero
		}

		b := binary.BigEndian.AppendUint64(nil, u)
		f := math.Float64frombits(u)

		v, err := UnpackForeign(IEEET, b)

		switch {
		case math.IsNaN(f):
			if !errors.Is(err, ErrNotANumber) {
				t.Fatalf("%016X: %v, want a NaN", u, err)
			}

			continue
		case math.IsInf(f, 0):
			if err == nil {
				t.Fatalf("%016X: no error for an infinity", u)
			}

			continue
		case err != nil:
			t.Fatalf("%016X: %v", u, err)
		}

		if got := v.Float64(); got != f {
			t.Fatalf("%016X: unpacked %g, want %g", u, got, f)
		}

		if f != 0 { // the VAX has no minus zero, so -0 packs as +0
			back, err := PackForeign(IEEET, v, big.ToNearestEven)
			if err != nil || !bytes.Equal(back, b) {
				t.Fatalf("%016X: packed back %X, %v", u, back, err)
			}
		}

		want := float32(f)
		if math.IsInf(float64(want), 0) || want == 0 {
			continue // overflow and underflow are the caller's
		}

		s, err := PackForeign(IEEES, v, big.ToNearestEven)
		if err != nil {
			t.Fatalf("%016X to S: %v", u, err)
		}

		if got := binary.BigEndian.Uint32(s); got != math.Float32bits(want) {
			t.Fatalf("%g to S: %08X, want %08X", f, got, math.Float32bits(want))
		}
	}
}

// TestForeignModes rounds 1 + 3/4 of S's last place, and minus it, in each
// mode.
func TestForeignModes(t *testing.T) {
	t.Parallel()

	x := new(big.Float).SetPrec(100).SetMantExp(big.NewFloat(3), -25) // 3/4 * 2^-23
	x.Add(x, big.NewFloat(1))

	for _, c := range []struct {
		mode     big.RoundingMode
		pos, neg uint32
	}{
		{big.ToNearestEven, 0x3F800001, 0xBF800001},
		{big.ToNearestAway, 0x3F800001, 0xBF800001},
		{big.ToZero, 0x3F800000, 0xBF800000},
		{big.AwayFromZero, 0x3F800001, 0xBF800001},
		{big.ToPositiveInf, 0x3F800001, 0xBF800000},
		{big.ToNegativeInf, 0x3F800000, 0xBF800001},
	} {
		for _, neg := range []bool{false, true} {
			v, want := FromBig(x), c.pos
			if neg {
				v, want = v.Neg(), c.neg
			}

			b, err := PackForeign(IEEES, v, c.mode)
			if err != nil || binary.BigEndian.Uint32(b) != want {
				t.Errorf("%v %v: %X %v, want %08X", c.mode, v, b, err, want)
			}
		}
	}
}

// TestForeignLimits: each format's largest value unpacks and packs back, one
// more of its last place overflows, and the least values and the formats'
// special forms come out as they should.
func TestForeignLimits(t *testing.T) {
	t.Parallel()

	for f := IEEES; f <= Cray; f++ {
		largest := ForeignLargest(f, false)

		v, err := UnpackForeign(f, largest)
		if err != nil {
			t.Fatalf("%v largest: %v", f, err)
		}

		back, err := PackForeign(f, v, big.ToNearestEven)
		if err != nil || !bytes.Equal(back, largest) {
			t.Errorf("%v largest: packed back %X, %v", f, back, err)
		}

		if _, err := PackForeign(f, v, big.AwayFromZero); err != nil {
			t.Errorf("%v largest, rounded up: %v", f, err)
		}

		bigger := AddExact(v, v)
		if _, err := PackForeign(f, bigger, big.ToZero); !errors.Is(err, ErrOverflow) {
			t.Errorf("%v twice the largest: %v, want an overflow", f, err)
		}

		neg, _ := UnpackForeign(f, ForeignLargest(f, true))
		if neg.Cmp(v.Neg()) != 0 {
			t.Errorf("%v: the largest negative is %v, want %v", f, neg, v.Neg())
		}
	}

	for _, c := range []struct {
		f    Foreign
		b    []byte
		want error
	}{
		{IEEES, []byte{0x7F, 0x80, 0, 0}, ErrPosInfinity},
		{IEEES, []byte{0xFF, 0x80, 0, 0}, ErrNegInfinity},
		{IEEES, []byte{0x7F, 0xC0, 0, 0}, ErrNotANumber},
		{IEEEX, ForeignInfinity(IEEEX, true), ErrNegInfinity},
		{IBMShort, []byte{0x41, 0x00, 0, 0}, ErrNotANumber},            // fraction 0, exponent 1
		{IBMShort, []byte{0x42, 0x01, 0, 0}, ErrNotANumber},            // first hex digit 0
		{IBMShort, []byte{0x80, 0, 0, 0}, nil},                         // -0
		{Cray, []byte{0x40, 0x01, 0x40, 0, 0, 0, 0, 0}, ErrNotANumber}, // top fraction bit 0
		{Cray, []byte{0x60, 0x00, 0x80, 0, 0, 0, 0, 0}, ErrNotANumber}, // exponent ^X6000
		{Cray, []byte{0x20, 0x00, 0x80, 0, 0, 0, 0, 0}, nil},           // exponent ^X2000
	} {
		if _, err := UnpackForeign(c.f, c.b); !errors.Is(err, c.want) {
			t.Errorf("%v %X: %v, want %v", c.f, c.b, err, c.want)
		}
	}

	// IEEE S's least denormal, and half of it to nearest even (zero: an
	// underflow) and up.
	least := []byte{0, 0, 0, 1}
	v, _ := UnpackForeign(IEEES, least)

	if v.Float64() != math.SmallestNonzeroFloat32 {
		t.Errorf("S's least denormal is %v", v)
	}

	half := FromBig(new(big.Float).SetMantExp(v.Big(), -1))
	if _, err := PackForeign(IEEES, half, big.ToNearestEven); !errors.Is(err, ErrUnderflow) {
		t.Errorf("half S's least denormal: %v, want an underflow", err)
	}

	if b, err := PackForeign(IEEES, half, big.ToPositiveInf); err != nil || !bytes.Equal(b, least) {
		t.Errorf("half S's least denormal, up: %X %v", b, err)
	}
}

// TestVAXModes: RoundMode on a VAX format, and Largest.
func TestVAXModes(t *testing.T) {
	t.Parallel()

	// 1 + 2^-24 is a tie in F: away from zero it goes up, to even down.
	tie := FromBig(new(big.Float).SetPrec(60).SetMantExp(big.NewFloat(1), -24))
	tie = AddExact(tie, FromInt(1))

	up, _ := RoundMode(F, tie, big.ToNearestAway)
	down, _ := RoundMode(F, tie, big.ToNearestEven)

	if up.Cmp(FromInt(1)) <= 0 || down.Cmp(FromInt(1)) != 0 {
		t.Errorf("1+2^-24: away %v, even %v", up, down)
	}

	max, err := Unpack(F, Largest(F, false))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := PackMode(F, AddExact(max, max), big.ToZero); !errors.Is(err, ErrOverflow) {
		t.Errorf("twice F's largest: %v", err)
	}

	if b := Largest(F, true); b.Lo != 0xFFFFFFFF {
		t.Errorf("F's largest negative: %08X", b.Lo)
	}

	if b := Largest(F, false); b.Lo != 0xFFFF7FFF {
		t.Errorf("F's largest: %08X", b.Lo)
	}
}
