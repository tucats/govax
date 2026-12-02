package console

import (
	"fmt"
	"math/big"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/mthrtl/mthfn"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vaxfloat"
)

// PLIGRTL's complex H_floating routines held to an exact model
// (docs/planning/PHASE-136 - PLI COMPLEX.md, subtask 5). MTHRTL has complex
// routines for F, D, and G only, so PLIGRTL composes the H ones (PLIG$DIVCH,
// PLIG$CHABS, CHSQRT, CHEXP, CHLOG, CHSIN, CHCOS, CHPOWJ, CPOWH) from
// MTHRTL's real H_floating functions. This program computes each of them,
// compiled /G_FLOAT, for a handful of arguments, in H_floating and, beside
// it, in G_floating by MTHRTL's own routines, and writes every result's bits
// (UNSPEC through B4, so nothing is lost to a decimal conversion). The test
// works each function's exact value from the arguments' bits at 400 bits
// (internal/mthrtl/mthfn's big-number functions) and measures each result's
// error in units of its format's last place, relative to the exact value's
// modulus: MTHRTL's G results, each part rounded once, are within 1 such
// unit; PLIGRTL's H results, composed of several rounded steps, must be
// within hUnits, which holds them to the G routines' accuracy in all but
// the last few of their bits.
const pliComplexHProgram = `CH: PROCEDURE OPTIONS(MAIN);
    DECLARE (Z, W, R) COMPLEX FLOAT BINARY(113), (ZG, WG, RG) COMPLEX FLOAT BINARY(53);
    DECLARE RP(2) FLOAT BINARY(113) BASED(ADDR(R)), RGP(2) FLOAT BINARY(53) BASED(ADDR(RG));
    DECLARE A(6) COMPLEX FLOAT BINARY(113) STATIC
        INITIAL(3+4I, -1.5+0.25I, 0.125-2I, -7-0.5I, 0.001+30I, -0.75+0I);
    DECLARE (I, N) FIXED BINARY(31);
    W = 0.5-1.25I;
    WG = W;
    R = W;
    RG = WG;
    CALL OUT('W');
    DO I = 1 TO 6;
        Z = A(I);
        ZG = Z;
        R = Z;
        RG = ZG;
        CALL OUT('Z');
        R = SQRT(Z);  RG = SQRT(ZG);  CALL OUT('SQRT');
        R = EXP(Z);  RG = EXP(ZG);  CALL OUT('EXP');
        R = LOG(Z);  RG = LOG(ZG);  CALL OUT('LOG');
        R = SIN(Z);  RG = SIN(ZG);  CALL OUT('SIN');
        R = COS(Z);  RG = COS(ZG);  CALL OUT('COS');
        R = ABS(Z);  RG = ABS(ZG);  CALL OUT('ABS');
        R = Z / W;  RG = ZG / WG;  CALL OUT('DIV');
        N = 3;
        R = Z ** N;  RG = ZG ** N;  CALL OUT('POW3');
        N = -2;
        R = Z ** N;  RG = ZG ** N;  CALL OUT('POWM2');
        R = Z ** W;  RG = ZG ** WG;  CALL OUT('POW');
    END;

OUT: PROCEDURE(WHAT);
    DECLARE WHAT CHARACTER(*);
    PUT SKIP EDIT(WHAT) (A);
    PUT SKIP EDIT(UNSPEC(RP(1)), ' ', UNSPEC(RP(2))) (B4(32), A, B4(32));
    PUT SKIP EDIT(UNSPEC(RGP(1)), ' ', UNSPEC(RGP(2))) (B4(16), A, B4(16));
END OUT;
END CH;
`

// hUnits is the most a PLIGRTL H_floating result may be from the exact value,
// in units of H's last place relative to the value's modulus. Measured
// (2026-12-02): every function within 1 but the complex power, 5.8, whose
// EXP of Y times a rounded LOG(X) magnifies LOG's last-place error by
// Y·LOG(X)'s size, as OTS$POWCC's own form would without its extra bits.
const hUnits = 8

// complexBits is a complex value, its parts decoded from the program's bits.
type complexBits struct{ re, im vaxfloat.Value }

// TestPLIComplexHAccuracy runs pliComplexHProgram and holds each result to
// the exact model.
func TestPLIComplexHAccuracy(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	d, c, buf := shareFindConsole(t, false)

	deleteFilesAfter(t, d, "CH")

	if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]CH.PLI"},
		rms.TextRecords, splitSource(pliComplexHProgram)); err != nil {
		t.Fatal(err)
	}

	buf.Reset()
	shareFindRun(t, d, "PLI/G_FLOAT CH")
	shareFindRun(t, d, "LINK CH")

	if out := buf.String(); out != "" {
		t.Fatalf("PLI/G_FLOAT CH, LINK CH said:\n%s", out)
	}

	lines := strings.Split(strings.TrimSpace(shareRun(t, d, buf, "CH")), "\n")

	var w, wg, z, zg complexBits

	for i := 0; i+2 < len(lines); i += 3 {
		what := strings.TrimSpace(lines[i])
		h := complexOf(t, vaxfloat.H, lines[i+1])
		g := complexOf(t, vaxfloat.G, lines[i+2])

		switch what {
		case "W":
			w, wg = h, g

			continue
		case "Z":
			z, zg = h, g

			continue
		}

		hRe, hIm, hok := exactComplex(what, z, w)
		gRe, gIm, gok := exactComplex(what, zg, wg)

		if !hok || !gok {
			t.Errorf("%s: no model", what)

			continue
		}

		hErr := unitsOff(vaxfloat.H, h, hRe, hIm)
		gErr := unitsOff(vaxfloat.G, g, gRe, gIm)

		if hErr > hUnits || gErr > 1 {
			t.Errorf("%s of (%s, %s): H %.2f units off (at most %d), G %.2f (at most 1)",
				what, z.re.Text('E', 6), z.im.Text('E', 6), hErr, hUnits, gErr)
		}
	}

	if len(lines) < 3*61 {
		t.Fatalf("the program wrote %d lines:\n%s", len(lines), strings.Join(lines, "\n"))
	}
}

// complexOf decodes a line of two B4 fields, each a part's storage as
// UNSPEC gives it (its first bit the lowest of the lowest byte, four to a
// hexadecimal digit, the first the digit's most significant).
func complexOf(t *testing.T, f vaxfloat.Format, line string) complexBits {
	t.Helper()

	fields := strings.Fields(line)
	if len(fields) != 2 {
		t.Fatalf("not two parts: %q", line)
	}

	part := func(hex string) vaxfloat.Value {
		bytes := make([]byte, f.Size())

		for i, digit := range hex {
			var n int
			if _, err := fmt.Sscanf(string(digit), "%X", &n); err != nil {
				t.Fatalf("%q: %v", hex, err)
			}

			for j := range 4 {
				if n&(8>>j) != 0 {
					bit := 4*i + j
					bytes[bit/8] |= 1 << (bit % 8)
				}
			}
		}

		var bits vaxfloat.Bits
		for i, b := range bytes {
			if i < 8 {
				bits.Lo |= uint64(b) << (8 * i)
			} else {
				bits.Hi |= uint64(b) << (8 * (i - 8))
			}
		}

		v, err := vaxfloat.Unpack(f, bits)
		if err != nil {
			t.Fatalf("%q: %v", hex, err)
		}

		return v
	}

	return complexBits{part(fields[0]), part(fields[1])}
}

// modelBits is the model's precision.
const modelBits = 400

// exactComplex is the exact value of the function what of z (and w) at
// modelBits: the principal values, LOG's imaginary part from -pi to pi.
func exactComplex(what string, z, w complexBits) (re, im *big.Float, ok bool) {
	a, b := z.re.Big(), z.im.Big()
	c, d := w.re.Big(), w.im.Big()
	f := func() *big.Float { return new(big.Float).SetPrec(modelBits) }
	mul := func(x, y *big.Float) *big.Float { return f().Mul(x, y) }
	add := func(x, y *big.Float) *big.Float { return f().Add(x, y) }
	sub := func(x, y *big.Float) *big.Float { return f().Sub(x, y) }
	quo := func(x, y *big.Float) *big.Float { return f().Quo(x, y) }
	modulus := func(x, y *big.Float) *big.Float { return f().Sqrt(add(mul(x, x), mul(y, y))) }
	cmul := func(p, q, r, s *big.Float) (*big.Float, *big.Float) {
		return sub(mul(p, r), mul(q, s)), add(mul(q, r), mul(p, s))
	}
	clog := func(x, y *big.Float) (*big.Float, *big.Float) {
		return mthfn.Logarithm(modulus(x, y), modelBits), mthfn.Atan2Big(y, x, modelBits)
	}
	cexp := func(x, y *big.Float) (*big.Float, *big.Float) {
		e := mthfn.Exponential(x, modelBits)
		s, k := mthfn.SinCosBig(y, modelBits)

		return mul(e, k), mul(e, s)
	}

	switch what {
	case "SQRT":
		m := modulus(a, b)
		half := big.NewFloat(0.5)
		x := f().Sqrt(mul(add(m, a), half))
		y := f().Sqrt(mul(sub(m, a), half))

		if b.Sign() < 0 {
			y.Neg(y)
		}

		return x, y, true
	case "EXP":
		re, im = cexp(a, b)

		return re, im, true
	case "LOG":
		re, im = clog(a, b)

		return re, im, true
	case "SIN", "COS":
		s, k := mthfn.SinCosBig(a, modelBits)
		sh, ch := mthfn.SinhCoshBig(b, modelBits)

		if what == "SIN" {
			return mul(s, ch), mul(k, sh), true
		}

		return mul(k, ch), f().Neg(mul(s, sh)), true
	case "ABS":
		return modulus(a, b), f(), true
	case "DIV":
		den := add(mul(c, c), mul(d, d))

		return quo(add(mul(a, c), mul(b, d)), den), quo(sub(mul(b, c), mul(a, d)), den), true
	case "POW3":
		p, q := cmul(a, b, a, b)
		re, im = cmul(p, q, a, b)

		return re, im, true
	case "POWM2":
		p, q := cmul(a, b, a, b)
		den := add(mul(p, p), mul(q, q))

		return quo(p, den), f().Neg(quo(q, den)), true
	case "POW":
		lr, li := clog(a, b)
		x, y := cmul(c, d, lr, li)
		re, im = cexp(x, y)

		return re, im, true
	}

	return nil, nil, false
}

// unitsOff is how far got is from the exact value, in units of format f's
// last place at the exact value's modulus: the larger part's error divided by
// 2^(e-p), e the modulus's exponent and p f's precision.
func unitsOff(f vaxfloat.Format, got complexBits, re, im *big.Float) float64 {
	n := func() *big.Float { return new(big.Float).SetPrec(modelBits) }
	errRe := n().Abs(n().Sub(got.re.Big(), re))
	errIm := n().Abs(n().Sub(got.im.Big(), im))

	worst := errRe
	if errIm.Cmp(worst) > 0 {
		worst = errIm
	}

	m := n().Sqrt(n().Add(n().Mul(re, re), n().Mul(im, im)))
	if m.Sign() == 0 {
		v, _ := worst.Float64()

		return v
	}

	unit := n().SetMantExp(big.NewFloat(1), m.MantExp(nil)-int(f.Precision()))
	v, _ := n().Quo(worst, unit).Float64()

	return v
}
