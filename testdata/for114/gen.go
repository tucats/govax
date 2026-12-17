//go:build ignore

// gen.go writes the Phase 114 probe (docs/planning/PHASE-114 - FORTRAN
// CONVERT.md, subtask 1): what VMS 7.1's FORRTL.EXE does with OPEN's CONVERT=,
// and what LIBRTL's CVT$CONVERT_FLOAT, which FORRTL calls for each floating
// item, returns. Only what they do is used, never their code. Run this from the
// repository root:
//
//	go run testdata/for114/gen.go
//
// It writes for114.mar (part C, CVT$CONVERT_FLOAT from a table of rows; part F,
// FORRTL's cases), for114m.mar (the CVT$_ condition values and texts),
// def_cvt.mar ($CVTDEF's values), for114.opt, for114.com, for114b.com,
// exchange.cmd, and copyout.cmd. The FORRTL part has the form of
// testdata/for88's, which its helpers come from. It also writes for114d.mar,
// round 2 (subtask 6): direct and keyed I/O, run on VMS's FORRTL over govax.
package main

import (
	"fmt"
	"log"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"strings"
)

const dir = "testdata/for114"

// FOR$OPEN's keyword codes and mechanisms (testdata/for81's README).
const (
	mWordImm = 2 // the value in the high word
	mDescRef = 7 // the next argument is a descriptor's address
	mLongVal = 4 // the next argument is the value
	kAccess  = 4
	kForm    = 5
	kRecl    = 6
	kFile    = 14
	kStatus  = 15
	kOrg     = 19
	kKey     = 23
	kConvert = 27
)

const (
	sOld, sNew                     = 1, 2
	aDirect, aSeq, aKeyed          = 1, 2, 4
	fFmt, fUnf                     = 1, 2
	oIdx                           = 3
	tInt                           = 8 // KEY='s signed integer type
	cLittle, cBig, cCray, cIBM     = 1, 2, 3, 4
	cVAXD, cVAXG, cFDX, cFGX       = 5, 6, 7, 8
	optBigEndian                   = 0x20 // what FORRTL passes for BIG_ENDIAN, CRAY, IBM
	typeF, typeD, typeG, typeH     = 0, 1, 2, 3
	typeS, typeT, typeIBML         = 4, 5, 6
	typeIBMS, typeCRAY, typeX      = 7, 8, 9
	dtypeL, dtypeF, dtypeD, dtypeT = 8, 10, 11, 14
)

// The CVT$ type codes, found by watching FORRTL's calls over govax (the phase
// doc's A.2): each one's name and size.
var typeNames = []string{"F", "D", "G", "H", "S", "T", "IBML", "IBMS", "CRAY", "X"}
var typeSizes = []int{4, 8, 8, 16, 4, 8, 8, 4, 8, 16}

var convNames = []string{"", "LITTLE_ENDIAN", "BIG_ENDIAN", "CRAY", "IBM", "VAXD", "VAXG", "FDX", "FGX", "NATIVE"}

// ----------------------------------------------------------------------------
// Values.

// A vaxValue is a VAX floating value: a decimal for MACRO's directive, or raw
// words (most significant first, as the VAX stores them).
type vaxValue struct {
	title string
	dec   string   // MACRO's decimal, or ""
	words []uint16 // the raw words, when dec is ""
}

// directive is the data directive for the value in format t (F, D, G, H).
func (v vaxValue) directive(t int) string {
	if v.dec != "" {
		return fmt.Sprintf(".%s_FLOATING\t%s", typeNames[t], v.dec)
	}

	ws := make([]string, len(v.words))
	for i, w := range v.words {
		ws[i] = fmt.Sprintf("^X%04X", w)
	}

	return ".WORD\t" + strings.Join(ws, ",")
}

// The VAX formats: exponent bits, fraction bits (no hidden bit), bias. A value
// is 0.1f times 2 to the power of the exponent less the bias.
var vaxLayouts = map[int]struct{ ebits, fbits, bias int }{
	typeF: {8, 23, 128}, typeD: {8, 55, 128}, typeG: {11, 52, 1024}, typeH: {15, 112, 16384},
}

// vaxRaw packs a sign, exponent field, and fraction field into the VAX's words.
func vaxRaw(t, sign, exp int, frac *big.Int) []uint16 {
	l := vaxLayouts[t]
	n := 1 + l.ebits + l.fbits
	x := new(big.Int).Set(frac)
	x.Or(x, new(big.Int).Lsh(big.NewInt(int64(exp)), uint(l.fbits)))

	if sign != 0 {
		x.SetBit(x, n-1, 1)
	}

	words := make([]uint16, n/16)
	for i := range words {
		shift := uint(n - 16*(i+1))
		words[i] = uint16(new(big.Int).Rsh(x, shift).Uint64() & 0xFFFF)
	}

	return words
}

// vaxExact is x in format t, which must hold it exactly.
func vaxExact(t int, x *big.Float) []uint16 {
	l := vaxLayouts[t]
	sign := 0

	if x.Sign() < 0 {
		sign = 1
		x = new(big.Float).Neg(x)
	}

	mant := new(big.Float)
	e := x.MantExp(mant) // x = mant * 2**e, 0.5 <= mant < 1
	scaled := new(big.Float).SetMantExp(mant, l.fbits+1)
	m, acc := scaled.Int(nil)

	if acc != big.Exact {
		log.Fatalf("%v isn't exact in %s", x, typeNames[t])
	}

	m.Sub(m, new(big.Int).Lsh(big.NewInt(1), uint(l.fbits)))

	return vaxRaw(t, sign, e+l.bias, m)
}

// ones is a fraction field of all ones.
func ones(t int) *big.Int {
	return new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), uint(vaxLayouts[t].fbits)), big.NewInt(1))
}

// onePlus is 1 + the sum of the powers of 2 given (negative exponents).
func onePlus(pows ...int) *big.Float {
	x := new(big.Float).SetPrec(300).SetInt64(1)
	for _, p := range pows {
		x.Add(x, new(big.Float).SetMantExp(big.NewFloat(1), p))
	}

	return x
}

func pow2(e int) *big.Float { return new(big.Float).SetPrec(300).SetMantExp(big.NewFloat(1), e) }

var decimals = []string{"0.0", "1.0", "-1.0", "0.5", "1.5", "-2.5", "0.1",
	"3.14159265358979323846264338327950288", "1.0E10", "-123456.789", "1.0E-30", "1.0E30"}

// vaxValues are each VAX format's values, written by FORRTL and converted by
// CVT$CONVERT_FLOAT.
func vaxValues(t int) []vaxValue {
	var vs []vaxValue

	for _, d := range decimals {
		vs = append(vs, vaxValue{title: d, dec: d})
	}

	l := vaxLayouts[t]
	maxExp := 1<<l.ebits - 1
	raw := func(title string, sign, exp int, frac *big.Int) {
		vs = append(vs, vaxValue{title: title, words: vaxRaw(t, sign, exp, frac)})
	}
	exact := func(title string, x *big.Float) {
		vs = append(vs, vaxValue{title: title, words: vaxExact(t, x)})
	}

	raw("min", 0, 1, big.NewInt(0))
	raw("min, all fraction", 0, 1, ones(t))
	raw("min * 2", 0, 2, big.NewInt(0))
	raw("max", 0, maxExp, ones(t))
	raw("-max", 1, maxExp, ones(t))
	raw("reserved operand", 1, 0, big.NewInt(0))
	raw("reserved operand, fraction", 1, 0, big.NewInt(5))
	raw("dirty zero", 0, 0, big.NewInt(1))

	switch t {
	case typeF:
		vs = append(vs, vaxValue{title: "1.0E38", dec: "1.0E38"}, vaxValue{title: "1.7E38", dec: "1.7E38"},
			vaxValue{title: "3.0E-39", dec: "3.0E-39"}, vaxValue{title: "1.0E-38", dec: "1.0E-38"})
		exact("1+2^-22 (IBM tie, even)", onePlus(-22))
		exact("1+3*2^-22 (IBM tie, odd)", onePlus(-21, -22))
		exact("1+2^-23", onePlus(-23))
		exact("-(1+2^-22)", new(big.Float).Neg(onePlus(-22)))
	case typeD, typeG:
		vs = append(vs, vaxValue{title: "1.0E38", dec: "1.0E38"}, vaxValue{title: "1.7E38", dec: "1.7E38"})
		if t == typeG {
			for _, d := range []string{"1.8E38", "1.0E75", "1.0E76", "1.0E300", "-1.0E300", "1.0E-300", "1.0E-39", "8.0E307", "1.0E-308"} {
				vs = append(vs, vaxValue{title: d, dec: d})
			}
		}
		if t == typeD {
			exact("1+2^-53 (T tie, even)", onePlus(-53))
			exact("1+3*2^-53 (T tie, odd)", onePlus(-52, -53))
			exact("1+2^-53+2^-54 (past T tie)", onePlus(-53, -54))
			exact("-(1+2^-53)", new(big.Float).Neg(onePlus(-53)))
			exact("1+2^-55", onePlus(-55))
			exact("1+2^-54", onePlus(-54))
		} else {
			exact("1+2^-52", onePlus(-52))
		}
		exact("1+2^-48 (CRAY tie, even)", onePlus(-48))
		exact("1+3*2^-48 (CRAY tie, odd)", onePlus(-47, -48))
		exact("0.5+2^-49 (CRAY tie)", new(big.Float).Add(pow2(-1), pow2(-49)))
	case typeH:
		for _, d := range []string{"1.0E4000", "-1.0E4000", "1.0E-4000", "1.0E-4930", "1.0E4931"} {
			vs = append(vs, vaxValue{title: d, dec: d})
		}
		exact("1+2^-112", onePlus(-112))
	}

	return vs
}

// A foreign value is bytes as a file holds them (IEEE little-endian, IBM and
// CRAY big-endian).
type foreign struct {
	title string
	b     []byte
}

func le32(u uint32) []byte { return []byte{byte(u), byte(u >> 8), byte(u >> 16), byte(u >> 24)} }

func le64(u uint64) []byte {
	b := make([]byte, 8)
	for i := range b {
		b[i] = byte(u >> (8 * i))
	}

	return b
}

func be64(u uint64) []byte {
	b := le64(u)
	reverse(b)

	return b
}

func reverse(b []byte) {
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
}

func parse(s string) *big.Float {
	x, _, err := big.ParseFloat(s, 10, 400, big.ToNearestEven)
	if err != nil {
		log.Fatal(err)
	}

	return x
}

var foreignDecimals = []string{"0", "1", "-1", "0.5", "1.5", "-2.5", "0.1",
	"3.14159265358979323846264338327950288419716939937510", "1e10", "-123456.789", "1e-30", "1e30"}

func ieeeS() []foreign {
	var fs []foreign

	for _, d := range append(foreignDecimals, "1e38", "1.7e38", "2e38", "1.5e-38", "3e-39", "2e-39", "1e-45") {
		f, _ := parse(d).Float32()
		fs = append(fs, foreign{d, le32(math.Float32bits(f))})
	}

	for _, r := range []struct {
		t string
		u uint32
	}{{"-0", 0x80000000}, {"max", 0x7F7FFFFF}, {"2^127", 0x7F000000}, {"min normal", 0x00800000},
		{"2^-128 (F min)", 0x00200000}, {"2^-129", 0x00100000}, {"max denormal", 0x007FFFFF}, {"min denormal", 0x00000001},
		{"+Inf", 0x7F800000}, {"-Inf", 0xFF800000}, {"quiet NaN", 0x7FC00000}, {"signaling NaN", 0x7F800001},
		{"-quiet NaN", 0xFFC00000}} {
		fs = append(fs, foreign{r.t, le32(r.u)})
	}

	return fs
}

func ieeeT() []foreign {
	var fs []foreign

	for _, d := range append(foreignDecimals, "1e38", "1.7e38", "2e38", "1e-39", "1e300", "-1e300", "1e-300", "1e-310", "5e-324") {
		f, _ := parse(d).Float64()
		fs = append(fs, foreign{d, le64(math.Float64bits(f))})
	}

	for _, r := range []struct {
		t string
		u uint64
	}{{"-0", 1 << 63}, {"max", 0x7FEFFFFFFFFFFFFF}, {"2^1023", 0x7FE0000000000000}, {"below 2^1023", 0x7FDFFFFFFFFFFFFF},
		{"2^127", 0x47E0000000000000}, {"2^-128 (D min)", 0x37F0000000000000}, {"2^-129", 0x37E0000000000000},
		{"min normal", 0x0010000000000000}, {"2^-1024 (G min)", 0x0004000000000000}, {"2^-1025", 0x0002000000000000},
		{"max denormal", 0x000FFFFFFFFFFFFF}, {"min denormal", 1},
		{"1+2^-52", 0x3FF0000000000001}, {"+Inf", 0x7FF0000000000000}, {"-Inf", 0xFFF0000000000000},
		{"quiet NaN", 0x7FF8000000000000}, {"signaling NaN", 0x7FF0000000000001}} {
		fs = append(fs, foreign{r.t, le64(r.u)})
	}

	return fs
}

// xBytes is x in IEEE X, little-endian, rounded to nearest even; x must be a
// normal X value.
func xBytes(x *big.Float) []byte {
	y := new(big.Float).SetPrec(113).SetMode(big.ToNearestEven).Set(x)
	sign := y.Sign() < 0
	y.Abs(y)
	mant := new(big.Float)
	e := y.MantExp(mant)
	m, _ := new(big.Float).SetMantExp(mant, 113).Int(nil)
	m.Sub(m, new(big.Int).Lsh(big.NewInt(1), 112))
	m.Or(m, new(big.Int).Lsh(big.NewInt(int64(e-1+16383)), 112))

	if sign {
		m.SetBit(m, 127, 1)
	}

	return xFromInt(m)
}

func xFromInt(m *big.Int) []byte {
	b := make([]byte, 16)
	mb := m.Bytes()

	for i := range mb {
		b[i] = mb[len(mb)-1-i]
	}

	return b
}

func xRaw(sign, exp int, frac *big.Int) []byte {
	m := new(big.Int).Set(frac)
	m.Or(m, new(big.Int).Lsh(big.NewInt(int64(exp)), 112))

	if sign != 0 {
		m.SetBit(m, 127, 1)
	}

	return xFromInt(m)
}

func ieeeX() []foreign {
	var fs []foreign

	for _, d := range append(foreignDecimals[1:], "1e4000", "-1e4000", "1e-4000") {
		fs = append(fs, foreign{d, xBytes(parse(d))})
	}

	all := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 112), big.NewInt(1))
	bit := func(n int) *big.Int { return new(big.Int).Lsh(big.NewInt(1), uint(n)) }
	fs = append([]foreign{{"0", make([]byte, 16)}}, fs...)
	fs = append(fs,
		foreign{"-0", xRaw(1, 0, big.NewInt(0))},
		foreign{"max", xRaw(0, 0x7FFE, all)},
		foreign{"2^16383", xRaw(0, 0x7FFE, big.NewInt(0))},
		foreign{"below 2^16383 (H max)", xRaw(0, 0x7FFD, all)},
		foreign{"min normal", xRaw(0, 1, big.NewInt(0))},
		foreign{"2^-16384 (H min, denormal)", xRaw(0, 0, bit(110))},
		foreign{"2^-16385", xRaw(0, 0, bit(109))},
		foreign{"max denormal", xRaw(0, 0, all)},
		foreign{"min denormal", xRaw(0, 0, big.NewInt(1))},
		foreign{"1+2^-112", xRaw(0, 16383, big.NewInt(1))},
		foreign{"+Inf", xRaw(0, 0x7FFF, big.NewInt(0))},
		foreign{"-Inf", xRaw(1, 0x7FFF, big.NewInt(0))},
		foreign{"quiet NaN", xRaw(0, 0x7FFF, bit(111))},
		foreign{"signaling NaN", xRaw(0, 0x7FFF, big.NewInt(1))})

	return fs
}

// ibm is x in IBM System/370 hexadecimal floating point, digits hex digits of
// fraction, big-endian, rounded to nearest (half away from zero).
func ibm(x *big.Float, digits int) []byte {
	b := make([]byte, 1+digits/2)
	if x.Sign() == 0 {
		return b
	}

	sign := x.Sign() < 0
	a := new(big.Float).SetPrec(400).Abs(x)
	e := 0
	sixteen := big.NewFloat(16)

	for a.Cmp(big.NewFloat(1)) >= 0 {
		a.Quo(a, sixteen)
		e++
	}

	for a.Cmp(big.NewFloat(1.0/16)) < 0 {
		a.Mul(a, sixteen)
		e--
	}

	scaled := new(big.Float).Mul(a, new(big.Float).SetMantExp(big.NewFloat(1), 4*digits))
	scaled.Add(scaled, big.NewFloat(0.5))
	m, _ := scaled.Int(nil)

	if m.BitLen() > 4*digits {
		m.Rsh(m, 4)
		e++
	}

	b[0] = byte(e + 64)
	if sign {
		b[0] |= 0x80
	}

	mb := m.Bytes()
	copy(b[len(b)-len(mb):], mb)

	return b
}

func ibmValues(digits int) []foreign {
	var fs []foreign

	for _, d := range append(foreignDecimals, "1e38", "1.7e38", "2e38", "1e70", "-1e70", "1e-70") {
		fs = append(fs, foreign{d, ibm(parse(d), digits)})
	}

	n := 1 + digits/2
	raw := func(title string, hex uint64) {
		b := be64(hex)
		fs = append(fs, foreign{title, b[:n]})
	}

	if digits == 6 {
		raw("-0", 0x8000000000000000)
		raw("max", 0x7FFFFFFF00000000)
		raw("min", 0x0010000000000000)
		fs = append(fs, foreign{"2^-128 (F min)", ibm(pow2(-128), 6)})
		raw("unnormalized 1/16", 0x4200100000000000)
		raw("zero fraction, exponent 1", 0x4100000000000000)
	} else {
		raw("-0", 0x8000000000000000)
		raw("max", 0x7FFFFFFFFFFFFFFF)
		raw("min", 0x0010000000000000)
		raw("1-2^-56", 0x40FFFFFFFFFFFFFF)
		raw("1+2^-52", 0x4110000000000001)
		raw("unnormalized 1/16", 0x4200100000000000)
		raw("zero fraction, exponent 1", 0x4100000000000000)
	}

	return fs
}

// cray is x in CRAY floating point: a sign, a 15-bit exponent biased by 16384,
// and a 48-bit fraction with its leading bit kept, big-endian.
func cray(x *big.Float) []byte {
	if x.Sign() == 0 {
		return make([]byte, 8)
	}

	sign := x.Sign() < 0
	a := new(big.Float).SetPrec(400).Abs(x)
	mant := new(big.Float)
	e := a.MantExp(mant)
	scaled := new(big.Float).SetMantExp(mant, 48)
	scaled.Add(scaled, big.NewFloat(0.5))
	m, _ := scaled.Int(nil)

	if m.BitLen() > 48 {
		m.Rsh(m, 1)
		e++
	}

	u := m.Uint64() | uint64(e+16384)<<48
	if sign {
		u |= 1 << 63
	}

	return be64(u)
}

func crayValues() []foreign {
	var fs []foreign

	for _, d := range append(foreignDecimals, "1e38", "2e38", "1e300", "-1e300", "1e-300", "1e1000", "1e-1000") {
		fs = append(fs, foreign{d, cray(parse(d))})
	}

	for _, r := range []struct {
		t string
		u uint64
	}{{"-0", 1 << 63}, {"unnormalized 0.5", 0x4001400000000000}, {"zero fraction, exponent 1", 0x4001000000000000},
		{"exponent 0x6000", 0x6000800000000000}, {"exponent 0x1FFF", 0x1FFF800000000000},
		{"exponent 0x5FFF, max", 0x5FFFFFFFFFFFFFFF}, {"exponent 0x2000", 0x2000800000000000}} {
		fs = append(fs, foreign{r.t, be64(r.u)})
	}

	return fs
}

// foreignValues is the list for a CVT$ type code that isn't a VAX one.
func foreignValues(t int) []foreign {
	switch t {
	case typeS:
		return ieeeS()
	case typeT:
		return ieeeT()
	case typeX:
		return ieeeX()
	case typeIBMS:
		return ibmValues(6)
	case typeIBML:
		return ibmValues(14)
	case typeCRAY:
		return crayValues()
	}

	log.Fatalf("no foreign values for type %d", t)

	return nil
}

// ----------------------------------------------------------------------------
// The program.

type prog struct {
	name   string
	data   strings.Builder
	rows   strings.Builder
	code   strings.Builder
	drive  strings.Builder
	subs   strings.Builder
	body   *strings.Builder
	n      int
	nrow   int
	nsub   int
	ndat   int
	texts  map[string]string
	datums map[string]string
	inner  bool
}

func newProg(name string) *prog {
	return &prog{name: name, texts: map[string]string{}, datums: map[string]string{}}
}

func (p *prog) text(s string) string {
	if l, ok := p.texts[s]; ok {
		return l
	}

	l := fmt.Sprintf("T%d", len(p.texts))
	p.texts[s] = l
	fmt.Fprintf(&p.data, "%s:\t.ASCID\t~%s~\n", l, s)

	return l
}

// datum is a label for data the directive makes, longword-aligned.
func (p *prog) datum(directive string) string {
	if l, ok := p.datums[directive]; ok {
		return l
	}

	l := fmt.Sprintf("V%d", p.ndat)
	p.ndat++
	p.datums[directive] = l
	fmt.Fprintf(&p.data, "\t.ALIGN\tLONG\n%s:\t%s\n", l, directive)

	return l
}

func (p *prog) emit(format string, a ...any) { fmt.Fprintf(p.body, "\t"+format+"\n", a...) }

func (p *prog) section(s string) {
	fmt.Fprintf(&p.drive, "\tPUSHAB\t%s\n\tCALLS\t#1,G^LIB$PUT_OUTPUT\n", p.text("##### "+s))
}

// kase adds one FORRTL case, run under HND, units 10 and 11 closed after it.
func (p *prog) kase(title string, f func()) {
	n := p.n
	p.n++
	fmt.Fprintf(&p.drive, "\tPUSHAB\t%s\n\tCALLS\t#1,G^LIB$PUT_OUTPUT\n", p.text(fmt.Sprintf("#%d %s", n, title)))
	fmt.Fprintf(&p.drive, "\tCALLS\t#0,L^C%d\n\tCALLS\t#0,L^CLEAN\n", n)
	fmt.Fprintf(&p.code, "\t.ENTRY\tC%d,^M<R2,R3,R4,R5,R6,R7,R8,R9,R10,R11>\n\tMOVAB\tHND,(FP)\n", n)
	p.body = &p.code
	f()
	p.code.WriteString("\tRET\n")
}

// stmt puts a statement in a routine of its own under HND, so a severe
// condition unwinds only that statement.
func (p *prog) stmt(f func()) {
	if p.inner {
		f()
		return
	}

	id := p.nsub
	p.nsub++
	prev := p.body

	var b strings.Builder

	p.body = &b
	p.inner = true
	f()
	p.inner = false
	p.body = prev
	fmt.Fprintf(&p.subs, "\t.ENTRY\tS%d,^M<R2,R3,R4,R5,R6,R7,R8,R9,R10,R11>\n\tMOVAB\tHND,(FP)\n%s\tRET\n", id, b.String())
	p.emit("CALLS\t#0,L^S%d", id)
}

func (p *prog) call(routine string, show bool, args ...string) {
	if show {
		p.stmt(func() { p.call1(routine, show, args...) })
		return
	}

	p.call1(routine, show, args...)
}

func (p *prog) call1(routine string, show bool, args ...string) {
	for i := len(args) - 1; i >= 0; i-- {
		if strings.HasPrefix(args[i], "&") {
			p.emit("PUSHAB\t%s", args[i][1:])
		} else {
			p.emit("PUSHL\t%s", args[i])
		}
	}

	p.emit("CALLS\t#%d,G^%s", len(args), routine)

	if show {
		p.emit("PUSHL\tR0")
		p.emit("PUSHAB\t%s", p.text(strings.TrimPrefix(routine, "FOR$")))
		p.emit("CALLS\t#2,L^SHOW")
	}
}

type kw []string

func imm(code, v int) kw { return kw{fmt.Sprintf("#^X%04X%02X%02X", v&0xFFFF, mWordImm, code)} }
func text(p *prog, code int, s string) kw {
	return kw{fmt.Sprintf("#^X%02X%02X", mDescRef, code), "&" + p.text(s)}
}
func file(p *prog, name string) kw  { return text(p, kFile, name) }
func unit(u int) kw                 { return kw{fmt.Sprintf("#^X%04X0101", u&0xFFFF)} }
func conv(c int) kw                 { return imm(kConvert, c) }
func convText(p *prog, s string) kw { return text(p, kConvert, s) }
func acc(v int) kw                  { return imm(kAccess, v) }
func form(v int) kw                 { return imm(kForm, v) }
func recl(v int) kw                 { return imm(kRecl, v) }
func stat(v int) kw                 { return imm(kStatus, v) }
func org(v int) kw                  { return imm(kOrg, v) }

var errFlag = kw{"#^X00010203"}

func args(kws ...kw) []string {
	var out []string
	for _, k := range kws {
		out = append(out, k...)
	}

	return out
}

func (p *prog) open(u int, kws ...kw) {
	p.call("FOR$OPEN", true, args(append([]kw{unit(u), errFlag}, kws...)...)...)
}

func (p *prog) closeU(u int) { p.call("FOR$CLOSE", true, args(unit(u), errFlag)...) }

// dump shows a closed file's records in hex.
func (p *prog) dump(name string) {
	p.stmt(func() {
		p.emit("PUSHAB\t%s", p.text(name))
		p.emit("CALLS\t#1,L^DUMPF")
	})
}

func (p *prog) inq(u int) {
	p.emit("PUSHL\t#^X%04X0101", u&0xFFFF)
	p.emit("CALLS\t#1,L^INQC")
}

func (p *prog) errs() { p.emit("CALLS\t#0,L^ERRS") }

func (p *prog) setLog(name, value string) {
	p.call("LIB$SET_LOGICAL", true, "&"+p.text(name), "&"+p.text(value))
}

func (p *prog) delLog(name string) { p.call("LIB$DELETE_LOGICAL", true, "&"+p.text(name)) }

// An item is one I/O list item: FORRTL's entry, its size, and how it's given.
type item struct {
	entry string // IO_F_R and its like; IO_T_DS; IO_X_DA
	dir   string // the data directive of a value written
	size  int
	dtype int // an array's (IO_X_DA) element type; its elements are size/elem
	elem  int
}

func scalar(entry, dir string, size int) item { return item{entry: entry, dir: dir, size: size} }

// vaxItem is a VAX floating value as an item of format t.
func vaxItem(t int, v vaxValue) item {
	return scalar("IO_"+typeNames[t]+"_R", v.directive(t), typeSizes[t])
}

// bytesItem is a text item of raw bytes.
func bytesItem(b []byte) item {
	hs := make([]string, len(b))
	for i, c := range b {
		hs[i] = fmt.Sprintf("^X%02X", c)
	}

	return item{entry: "IO_T_DS", dir: ".BYTE\t" + strings.Join(hs, ","), size: len(b)}
}

// writeArg is the item's argument for a WRITE: its value's address, or a
// descriptor of it.
func (p *prog) writeArg(it item) string {
	l := p.datum(it.dir)

	switch it.entry {
	case "IO_T_DS":
		return p.datum(fmt.Sprintf(".WORD\t%d\n\t.BYTE\t14,1\n\t.ADDRESS %s", it.size, l))
	case "IO_X_DA":
		return p.datum(fmt.Sprintf(".WORD\t%d\n\t.BYTE\t%d,4\n\t.ADDRESS %s\n\t.BYTE\t0,0,^X10,1\n\t.LONG\t%d",
			it.elem, it.dtype, l, it.size))
	}

	return l
}

// readArg is the item's argument for a READ into RB+off.
func (p *prog) readArg(it item, off int) string {
	switch it.entry {
	case "IO_T_DS":
		return p.datum(fmt.Sprintf(".WORD\t%d\n\t.BYTE\t14,1\n\t.ADDRESS RB+%d", it.size, off))
	case "IO_X_DA":
		return p.datum(fmt.Sprintf(".WORD\t%d\n\t.BYTE\t%d,4\n\t.ADDRESS RB+%d\n\t.BYTE\t0,0,^X10,1\n\t.LONG\t%d",
			it.elem, it.dtype, off, it.size))
	}

	return fmt.Sprintf("RB+%d", off)
}

// write is one unformatted WRITE of the items: sequential, or direct when rec > 0.
func (p *prog) write(u, rec int, items []item) {
	p.stmt(func() {
		if rec > 0 {
			p.call("FOR$WRITE_DU", false, fmt.Sprintf("#%d", u), fmt.Sprintf("#%d", rec))
		} else {
			p.call("FOR$WRITE_SU", false, fmt.Sprintf("#%d", u))
		}

		for _, it := range items {
			p.call("FOR$"+it.entry, false, "&"+p.writeArg(it))
		}

		p.call("FOR$IO_END", true)
	})
}

// read is one unformatted READ of the items into RB, shown in hex after.
func (p *prog) read(u, rec int, items []item) {
	p.readWith(func() {
		if rec > 0 {
			p.call("FOR$READ_DU", false, fmt.Sprintf("#%d", u), fmt.Sprintf("#%d", rec))
		} else {
			p.call("FOR$READ_SU", false, fmt.Sprintf("#%d", u))
		}
	}, items)
}

func (p *prog) readWith(begin func(), items []item) {
	p.stmt(func() {
		p.emit("CALLS\t#0,L^RDFILL")
		begin()

		off := 0
		for _, it := range items {
			p.call("FOR$"+it.entry, false, "&"+p.readArg(it, off))
			off += it.size
		}

		p.call("FOR$IO_END", true)
		p.emit("PUSHL\t#%d", off)
		p.emit("PUSHAB\tRB")
		p.emit("CALLS\t#2,L^HEXS")
	})
}

// A row is one call of CVT$CONVERT_FLOAT.
type row struct {
	title   string
	in, out int
	opts    int
	nargs   int
	inPlace bool
	dir     string // the input's directive, or
	b       []byte // its bytes
}

func (p *prog) addRow(r row) {
	n := p.nrow
	p.nrow++

	if r.nargs == 0 {
		r.nargs = 5
	}

	flags := r.nargs
	if r.inPlace {
		flags |= 0x100
	}

	fmt.Fprintf(&p.rows, "\t.ALIGN\tLONG\nCR%d:\t.LONG\t%d,%d,^X%X,^X%X\n", n, r.in, r.out, r.opts, flags)

	size := 0
	if r.dir != "" {
		fmt.Fprintf(&p.rows, "\t%s\n", r.dir)
		size = 4 // a bad type's input is a longword
		if r.in >= 0 && r.in < len(typeSizes) {
			size = typeSizes[r.in]
		}
	} else {
		hs := make([]string, len(r.b))
		for i, c := range r.b {
			hs[i] = fmt.Sprintf("^X%02X", c)
		}
		fmt.Fprintf(&p.rows, "\t.BYTE\t%s\n", strings.Join(hs, ","))
		size = len(r.b)
	}

	if size < 16 {
		fmt.Fprintf(&p.rows, "\t.BLKB\t%d\n", 16-size)
	}

	fmt.Fprintf(&p.rows, "\t.ASCIC\t~#C%d %s~\n", n, r.title)
	fmt.Fprintf(&p.data, "\t.ADDRESS CR%d\n", n) // into the table CVTTAB, built in order
}

func optName(o int) string {
	if o == optBigEndian {
		return " BE"
	}
	if o != 0 {
		return fmt.Sprintf(" opt=%X", o)
	}

	return ""
}

// cvtRows are part C's rows: every pair of types FORRTL uses, each way, with the
// options FORRTL gives and the other byte order, then the options and the
// arguments.
func cvtRows(p *prog) {
	type pair struct{ in, out int }

	writes := []pair{{typeF, typeS}, {typeF, typeIBMS}, {typeD, typeT}, {typeD, typeIBML}, {typeD, typeCRAY},
		{typeD, typeG}, {typeG, typeT}, {typeG, typeIBML}, {typeG, typeCRAY}, {typeG, typeD}, {typeH, typeX}}

	for _, w := range writes {
		for _, o := range []int{0, optBigEndian} {
			if (w.out == typeD || w.out == typeG) && o != 0 {
				continue
			}

			for _, v := range vaxValues(w.in) {
				p.addRow(row{title: fmt.Sprintf("%s>%s%s %s", typeNames[w.in], typeNames[w.out], optName(o), v.title),
					in: w.in, out: w.out, opts: o, dir: v.directive(w.in)})
			}
		}
	}

	reads := []pair{{typeS, typeF}, {typeIBMS, typeF}, {typeT, typeD}, {typeT, typeG}, {typeIBML, typeD},
		{typeIBML, typeG}, {typeCRAY, typeD}, {typeCRAY, typeG}, {typeX, typeH}}

	for _, rd := range reads {
		for _, o := range []int{0, optBigEndian} {
			for _, f := range foreignValues(rd.in) {
				b := append([]byte(nil), f.b...)
				if o == optBigEndian && (rd.in == typeS || rd.in == typeT || rd.in == typeX) {
					reverse(b)
				}

				p.addRow(row{title: fmt.Sprintf("%s>%s%s %s", typeNames[rd.in], typeNames[rd.out], optName(o), f.title),
					in: rd.in, out: rd.out, opts: o, b: b})
			}
		}
	}

	// VAX to VAX the other ways, which FORRTL doesn't use.
	for _, pr := range []pair{{typeF, typeD}, {typeD, typeF}, {typeF, typeH}, {typeH, typeF}, {typeG, typeH}, {typeH, typeD}} {
		for _, v := range vaxValues(pr.in)[:10] {
			p.addRow(row{title: fmt.Sprintf("%s>%s %s", typeNames[pr.in], typeNames[pr.out], v.title),
				in: pr.in, out: pr.out, dir: v.directive(pr.in)})
		}
	}

	// The options: each bit alone and some together, on rows that round, and on
	// ones that overflow or underflow.
	tie := vaxValue{words: vaxExact(typeD, onePlus(-53))}
	negTie := vaxValue{words: vaxExact(typeD, new(big.Float).Neg(onePlus(-53)))}
	sDenorm := le32(0x00100000)
	sDenormNeg := le32(0x80100000)
	tBig, _ := parse("1e300").Float64()

	for _, o := range []int{0, 1, 2, 4, 8, 0x10, 0x20, 0x40, 0x80, 0x100, 0x200, 3, 0x41, 0x11, 0xFFFFFFFF} {
		p.addRow(row{title: fmt.Sprintf("D>T opt=%X 1+2^-53", o), in: typeD, out: typeT, opts: o, dir: tie.directive(typeD)})
		p.addRow(row{title: fmt.Sprintf("D>T opt=%X -(1+2^-53)", o), in: typeD, out: typeT, opts: o, dir: negTie.directive(typeD)})
		p.addRow(row{title: fmt.Sprintf("S>F opt=%X 2^-129", o), in: typeS, out: typeF, opts: o, b: sDenorm})
		p.addRow(row{title: fmt.Sprintf("S>F opt=%X -2^-129", o), in: typeS, out: typeF, opts: o, b: sDenormNeg})
		p.addRow(row{title: fmt.Sprintf("T>D opt=%X 1e300", o), in: typeT, out: typeD, opts: o, b: le64(math.Float64bits(tBig))})
		p.addRow(row{title: fmt.Sprintf("T>D opt=%X 1+2^-52", o), in: typeT, out: typeD, opts: o, b: le64(0x3FF0000000000001)})
	}

	// The arguments: type codes past the table, no options argument, in place.
	one := vaxValue{dec: "1.0"}

	for _, t := range []int{10, 11, 255, -1} {
		p.addRow(row{title: fmt.Sprintf("in type %d", t), in: t, out: typeS, dir: ".LONG\t^X00004080"})
		p.addRow(row{title: fmt.Sprintf("out type %d", t), in: typeF, out: t, dir: one.directive(typeF)})
	}

	p.addRow(row{title: "F>S no options argument", in: typeF, out: typeS, nargs: 4, dir: one.directive(typeF)})
	p.addRow(row{title: "S>F no options argument", in: typeS, out: typeF, nargs: 4, b: le32(0x3F800000)})
	p.addRow(row{title: "F>S in place", in: typeF, out: typeS, inPlace: true, dir: one.directive(typeF)})
	p.addRow(row{title: "D>T in place", in: typeD, out: typeT, inPlace: true, dir: one.directive(typeD)})
	p.addRow(row{title: "F>F 1.0", in: typeF, out: typeF, dir: one.directive(typeF)})
	p.addRow(row{title: "S>S 1.0", in: typeS, out: typeS, b: le32(0x3F800000)})
	p.addRow(row{title: "S>S BE 1.0", in: typeS, out: typeS, opts: optBigEndian, b: le32(0x3F800000)})
	p.addRow(row{title: "S>T 1.0", in: typeS, out: typeT, b: le32(0x3F800000)})
	p.addRow(row{title: "T>X 1.0", in: typeT, out: typeX, b: le64(0x3FF0000000000000)})
	p.addRow(row{title: "IBMS>IBML 1.0", in: typeIBMS, out: typeIBML, b: []byte{0x41, 0x10, 0, 0}})
	p.addRow(row{title: "CRAY>IBML 1.0", in: typeCRAY, out: typeIBML, b: be64(0x4001800000000000)})
}

// allTypes is a record of every kind of item.
func allTypes() []item {
	return []item{
		scalar("IO_B_R", ".BYTE\t^X81", 1),
		scalar("IO_W_R", ".WORD\t^X1234", 2),
		scalar("IO_L_R", ".LONG\t^X12345678", 4),
		scalar("IO_WU_R", ".WORD\t^X0102", 2),
		scalar("IO_LU_R", ".LONG\t^X01020304", 4),
		scalar("IO_F_R", ".F_FLOATING\t1.5", 4),
		scalar("IO_D_R", ".D_FLOATING\t3.14159265358979323846", 8),
		scalar("IO_G_R", ".G_FLOATING\t3.14159265358979323846", 8),
		scalar("IO_H_R", ".H_FLOATING\t3.14159265358979323846", 16),
		scalar("IO_FC_R", ".F_FLOATING\t1.0,-2.0", 8),
		scalar("IO_DC_R", ".D_FLOATING\t1.0,-2.0", 16),
		scalar("IO_GC_R", ".G_FLOATING\t1.0,-2.0", 16),
		{entry: "IO_T_DS", dir: ".ASCII\t~ABCD~", size: 4},
		{entry: "IO_X_DA", dir: ".F_FLOATING\t1.0,2.0,3.0", size: 12, dtype: dtypeF, elem: 4},
		{entry: "IO_X_DA", dir: ".D_FLOATING\t1.0,-1.0", size: 16, dtype: dtypeD, elem: 8},
		{entry: "IO_X_DA", dir: ".LONG\t1,256", size: 8, dtype: dtypeL, elem: 4},
	}
}

// foreignFor is the format of the file's values for a type under a conversion,
// and whether FORRTL converts it at all.
func foreignFor(c, t int) (int, bool) {
	switch c {
	case cLittle, cBig:
		return map[int]int{typeF: typeS, typeD: typeT, typeG: typeT, typeH: typeX}[t], true
	case cCray:
		if t == typeD || t == typeG {
			return typeCRAY, true
		}
	case cIBM:
		switch t {
		case typeF:
			return typeIBMS, true
		case typeD, typeG:
			return typeIBML, true
		}
	case cVAXD:
		if t == typeG {
			return typeD, true
		}
	case cVAXG:
		if t == typeD {
			return typeG, true
		}
	case cFDX:
		switch t {
		case typeG:
			return typeD, true
		case typeH:
			return typeX, true
		}
	case cFGX:
		switch t {
		case typeD:
			return typeG, true
		case typeH:
			return typeX, true
		}
	}

	return 0, false
}

func cases() *prog {
	p := newProg("FOR114")

	fmt.Fprintf(&p.data, "\t.ALIGN\tLONG\nCVTTAB:\n")
	cvtRows(p)
	fmt.Fprintf(&p.data, "\t.LONG\t0\n")

	p.section("F1: every kind of item under each CONVERT=, written, its record, and read back")

	for c := 1; c <= 9; c++ {
		c := c
		name := fmt.Sprintf("A%d.DAT", c)
		p.kase(fmt.Sprintf("%s: every item", convNames[c]), func() {
			p.open(10, file(p, name), form(fUnf), conv(c), stat(sNew))
			p.inq(10)
			p.write(10, 0, allTypes())
			p.closeU(10)
			p.dump(name)
			p.open(10, file(p, name), form(fUnf), conv(c), stat(sOld))
			p.read(10, 0, allTypes())
			p.errs()
		})
	}

	p.section("F2: each format's values written under each CONVERT= that converts it")

	for c := 1; c <= 8; c++ {
		for t := typeF; t <= typeH; t++ {
			if _, ok := foreignFor(c, t); !ok {
				continue
			}

			c, t := c, t
			name := fmt.Sprintf("W%d%s.DAT", c, typeNames[t])
			p.kase(fmt.Sprintf("%s: %s values written", convNames[c], typeNames[t]), func() {
				var items []item
				for _, v := range vaxValues(t) {
					items = append(items, vaxItem(t, v))
				}

				p.open(10, file(p, name), form(fUnf), conv(c), stat(sNew))
				p.write(10, 0, items)
				p.errs()
				p.closeU(10)
				p.dump(name)
			})
		}
	}

	p.section("F3: the other formats' values read under each CONVERT= into each format")

	for c := 1; c <= 8; c++ {
		for t := typeF; t <= typeH; t++ {
			from, ok := foreignFor(c, t)
			if !ok {
				continue
			}

			c, t := c, t
			name := fmt.Sprintf("R%d%s.DAT", c, typeNames[t])
			p.kase(fmt.Sprintf("%s: %s read as %s", convNames[c], typeNames[from], typeNames[t]), func() {
				var raw, items []item

				if from <= typeH {
					for _, v := range vaxValues(from) {
						raw = append(raw, vaxItem(from, v))
						items = append(items, scalar("IO_"+typeNames[t]+"_R", "", typeSizes[t]))
					}
				} else {
					for _, f := range foreignValues(from) {
						b := append([]byte(nil), f.b...)
						if c == cBig {
							reverse(b)
						}
						raw = append(raw, bytesItem(b))
						items = append(items, scalar("IO_"+typeNames[t]+"_R", "", typeSizes[t]))
					}
				}

				p.open(10, file(p, name), form(fUnf), stat(sNew))
				p.write(10, 0, raw)
				p.closeU(10)
				p.open(10, file(p, name), form(fUnf), conv(c), stat(sOld))
				p.read(10, 0, items)
				p.errs()
			})
		}
	}

	p.section("F4: a failing item, and what's around it")

	p.kase("LITTLE_ENDIAN: +Inf read between two good values, into F", func() {
		name := "E1.DAT"
		p.open(10, file(p, name), form(fUnf), stat(sNew))
		p.write(10, 0, []item{bytesItem(le32(0x3F800000)), bytesItem(le32(0x7F800000)), bytesItem(le32(0x40000000))})
		p.closeU(10)
		p.open(10, file(p, name), form(fUnf), conv(cLittle), stat(sOld))
		f := scalar("IO_F_R", "", 4)
		p.read(10, 0, []item{f, f, f})
		p.errs()
		p.read(10, 0, []item{f})
		p.errs()
	})
	p.kase("LITTLE_ENDIAN: a reserved operand written between two good values", func() {
		name := "E2.DAT"
		p.open(10, file(p, name), form(fUnf), conv(cLittle), stat(sNew))
		p.write(10, 0, []item{scalar("IO_F_R", ".F_FLOATING\t1.0", 4), scalar("IO_F_R", ".LONG\t^X00008000", 4),
			scalar("IO_F_R", ".F_FLOATING\t2.0", 4)})
		p.errs()
		p.write(10, 0, []item{scalar("IO_F_R", ".F_FLOATING\t3.0", 4)})
		p.closeU(10)
		p.dump(name)
	})
	p.kase("VAXD: G 1.0E300 written, then a good record", func() {
		name := "E3.DAT"
		p.open(10, file(p, name), form(fUnf), conv(cVAXD), stat(sNew))
		p.write(10, 0, []item{scalar("IO_G_R", ".G_FLOATING\t1.0E300", 8), scalar("IO_L_R", ".LONG\t7", 4)})
		p.errs()
		p.write(10, 0, []item{scalar("IO_G_R", ".G_FLOATING\t2.0", 8)})
		p.closeU(10)
		p.dump(name)
	})
	p.kase("LITTLE_ENDIAN: a NaN in a COMPLEX's imaginary part, read", func() {
		name := "E4.DAT"
		p.open(10, file(p, name), form(fUnf), stat(sNew))
		p.write(10, 0, []item{bytesItem(append(le32(0x3F800000), le32(0x7FC00000)...))})
		p.closeU(10)
		p.open(10, file(p, name), form(fUnf), conv(cLittle), stat(sOld))
		p.read(10, 0, []item{scalar("IO_FC_R", "", 8)})
		p.errs()
	})
	p.kase("LITTLE_ENDIAN: an F array with -Inf in the middle, read", func() {
		name := "E5.DAT"
		p.open(10, file(p, name), form(fUnf), stat(sNew))
		p.write(10, 0, []item{bytesItem(append(append(le32(0x3F800000), le32(0xFF800000)...), le32(0x40400000)...))})
		p.closeU(10)
		p.open(10, file(p, name), form(fUnf), conv(cLittle), stat(sOld))
		p.read(10, 0, []item{{entry: "IO_X_DA", size: 12, dtype: dtypeF, elem: 4}})
		p.errs()
	})

	p.section("F5: FOR$CONVERTnnn, the logical name")

	for _, v := range []string{"NATIVE", "LITTLE_ENDIAN", "BIG_ENDIAN", "CRAY", "IBM", "VAXD", "VAXG", "FDX", "FGX",
		"little_endian", "Big_Endian", "JUNK", "2", "BIG", " BIG_ENDIAN", "BIG_ENDIAN "} {
		v := v
		name := "L" + fmt.Sprint(p.n) + ".DAT"
		p.kase(fmt.Sprintf("FOR$CONVERT010 is |%s|, no CONVERT=", v), func() {
			p.setLog("FOR$CONVERT010", v)
			p.open(10, file(p, name), form(fUnf), stat(sNew))
			p.inq(10)
			p.write(10, 0, []item{scalar("IO_L_R", ".LONG\t^X12345678", 4), scalar("IO_F_R", ".F_FLOATING\t1.5", 4),
				scalar("IO_D_R", ".D_FLOATING\t1.5", 8)})
			p.closeU(10)
			p.delLog("FOR$CONVERT010")
			p.dump(name)
		})
	}

	p.kase("FOR$CONVERT010 BIG_ENDIAN and CONVERT='LITTLE_ENDIAN'", func() {
		p.setLog("FOR$CONVERT010", "BIG_ENDIAN")
		p.open(10, file(p, "L2A.DAT"), form(fUnf), conv(cLittle), stat(sNew))
		p.inq(10)
		p.write(10, 0, []item{scalar("IO_L_R", ".LONG\t^X12345678", 4), scalar("IO_F_R", ".F_FLOATING\t1.5", 4)})
		p.closeU(10)
		p.delLog("FOR$CONVERT010")
		p.dump("L2A.DAT")
	})
	p.kase("FOR$CONVERT010 NATIVE and CONVERT='BIG_ENDIAN'", func() {
		p.setLog("FOR$CONVERT010", "NATIVE")
		p.open(10, file(p, "L2B.DAT"), form(fUnf), conv(cBig), stat(sNew))
		p.inq(10)
		p.write(10, 0, []item{scalar("IO_L_R", ".LONG\t^X12345678", 4)})
		p.closeU(10)
		p.delLog("FOR$CONVERT010")
		p.dump("L2B.DAT")
	})
	p.kase("FOR$CONVERT010 JUNK and CONVERT='BIG_ENDIAN'", func() {
		p.setLog("FOR$CONVERT010", "JUNK")
		p.open(10, file(p, "L2C.DAT"), form(fUnf), conv(cBig), stat(sNew))
		p.inq(10)
		p.write(10, 0, []item{scalar("IO_L_R", ".LONG\t^X12345678", 4)})
		p.closeU(10)
		p.delLog("FOR$CONVERT010")
		p.dump("L2C.DAT")
	})
	p.kase("FOR$CONVERT010 defined after the OPEN", func() {
		p.open(10, file(p, "L2D.DAT"), form(fUnf), stat(sNew))
		p.setLog("FOR$CONVERT010", "BIG_ENDIAN")
		p.inq(10)
		p.write(10, 0, []item{scalar("IO_L_R", ".LONG\t^X12345678", 4)})
		p.closeU(10)
		p.delLog("FOR$CONVERT010")
		p.dump("L2D.DAT")
	})
	p.kase("FOR$CONVERT10, not three digits", func() {
		p.setLog("FOR$CONVERT10", "BIG_ENDIAN")
		p.open(10, file(p, "L2E.DAT"), form(fUnf), stat(sNew))
		p.inq(10)
		p.write(10, 0, []item{scalar("IO_L_R", ".LONG\t^X12345678", 4)})
		p.closeU(10)
		p.delLog("FOR$CONVERT10")
		p.dump("L2E.DAT")
	})
	p.kase("FOR$CONVERT011 BIG_ENDIAN, unit 11 opened by its WRITE", func() {
		p.setLog("FOR$CONVERT011", "BIG_ENDIAN")
		p.write(11, 0, []item{scalar("IO_L_R", ".LONG\t^X12345678", 4)})
		p.inq(11)
		p.closeU(11)
		p.delLog("FOR$CONVERT011")
		p.dump("FOR011.DAT")
	})
	p.kase("FOR$CONVERT010 BIG_ENDIAN on a formatted unit", func() {
		p.setLog("FOR$CONVERT010", "BIG_ENDIAN")
		p.open(10, file(p, "L2F.DAT"), stat(sNew))
		p.inq(10)
		p.closeU(10)
		p.delLog("FOR$CONVERT010")
	})
	p.kase("FOR$CONVERT010 BIG_ENDIAN, CONVERT= with a text", func() {
		p.setLog("FOR$CONVERT010", "BIG_ENDIAN")
		p.open(10, file(p, "L2G.DAT"), form(fUnf), convText(p, "VAXG"), stat(sNew))
		p.inq(10)
		p.closeU(10)
		p.delLog("FOR$CONVERT010")
	})

	p.section("F6: direct access")

	p.kase("BIG_ENDIAN: a direct WRITE and READ", func() {
		rec := []item{scalar("IO_L_R", ".LONG\t^X12345678", 4), scalar("IO_D_R", ".D_FLOATING\t1.5", 8)}
		p.open(10, file(p, "D1.DAT"), form(fUnf), acc(aDirect), recl(3), conv(cBig), stat(sNew))
		p.write(10, 2, rec)
		p.closeU(10)
		p.dump("D1.DAT")
		p.open(10, file(p, "D1.DAT"), form(fUnf), acc(aDirect), recl(3), conv(cBig), stat(sOld))
		p.read(10, 2, []item{scalar("IO_L_R", "", 4), scalar("IO_D_R", "", 8)})
		p.read(10, 1, []item{scalar("IO_L_R", "", 4), scalar("IO_D_R", "", 8)})
	})
	p.kase("IBM: a direct WRITE and READ of F", func() {
		p.open(10, file(p, "D2.DAT"), form(fUnf), acc(aDirect), recl(1), conv(cIBM), stat(sNew))
		p.write(10, 1, []item{scalar("IO_F_R", ".F_FLOATING\t1.5", 4)})
		p.closeU(10)
		p.dump("D2.DAT")
		p.open(10, file(p, "D2.DAT"), form(fUnf), acc(aDirect), recl(1), conv(cIBM), stat(sOld))
		p.read(10, 1, []item{scalar("IO_F_R", "", 4)})
	})

	p.section("F7: an indexed file with an integer key")

	key := func(p *prog) kw {
		l := p.datum(fmt.Sprintf(".WORD\t0,3\n\t.LONG\t%d,1,4", tInt))
		return kw{fmt.Sprintf("#^X%02X%02X", mLongVal, kKey), "&" + l}
	}
	intKey := func(p *prog, v int) string {
		b := p.datum(fmt.Sprintf(".LONG\t%d", v))
		return p.datum(fmt.Sprintf(".WORD\t4\n\t.BYTE\t8,1\n\t.ADDRESS %s", b))
	}
	recItems := func(k int, s string) []item {
		return []item{scalar("IO_L_R", fmt.Sprintf(".LONG\t%d", k), 4), {entry: "IO_T_DS", dir: ".ASCII\t~" + s + "~", size: 4}}
	}
	rdItems := []item{scalar("IO_L_R", "", 4), {entry: "IO_T_DS", size: 4}}

	p.kase("BIG_ENDIAN: keys 1, 256, -1 written; read in order; read by KEY=", func() {
		kws := []kw{file(p, "K1.IDX"), form(fUnf), org(oIdx), acc(aKeyed), recl(2), key(p), conv(cBig)}
		p.open(10, append(kws, stat(sNew))...)
		p.write(10, 0, recItems(1, "ONE "))
		p.write(10, 0, recItems(256, "2-56"))
		p.write(10, 0, recItems(-1, "M1  "))
		p.closeU(10)
		p.dump("K1.IDX")
		p.open(10, append(kws, stat(sOld))...)
		p.read(10, 0, rdItems)
		p.read(10, 0, rdItems)
		p.read(10, 0, rdItems)
		for _, k := range []int{256, 65536, 1, 16777216} {
			k := k
			p.readWith(func() {
				p.call("FOR$READ_KU", false, "#10", "&"+intKey(p, k), "#0", "#0")
			}, rdItems)
		}
	})

	p.section("F8: a formatted unit with CONVERT=")

	p.kase("BIG_ENDIAN: a formatted WRITE", func() {
		p.open(10, file(p, "M1.DAT"), conv(cBig), stat(sNew))
		p.inq(10)
		p.stmt(func() {
			p.call("FOR$WRITE_SO", false, "#10", "&"+p.datum(".ASCIZ\t~(I12,F8.3)~"))
			p.call("FOR$IO_L_R", false, "&"+p.datum(".LONG\t^X12345678"))
			p.call("FOR$IO_F_R", false, "&"+p.datum(".F_FLOATING\t1.5"))
			p.call("FOR$IO_END", true)
		})
		p.closeU(10)
		p.dump("M1.DAT")
	})

	return p
}

// ----------------------------------------------------------------------------
// The files.

const com = `$ ! FOR114.COM - the Phase 114 probe: FORRTL's CONVERT= and CVT$CONVERT_FLOAT.
$ ! Written by testdata/for114/gen.go. Run it with the exchange volume's [000000]
$ ! as the default directory:
$ !
$ !     @FOR114/OUTPUT=FOR114.LOG
$ !
$ SET NOON
$ SET VERIFY
$ WRITE SYS$OUTPUT F$GETSYI("VERSION"), " ", F$GETSYI("HW_NAME")
$ ! $CVTDEF's values (may fail if VMS 7.1 has no such macro).
$ MACRO/NOLIST DEF_CVT
$ ! The CVT$_ condition values and their texts (LINK may warn of names it lacks).
$ MACRO/NOLIST FOR114M
$ LINK/NOMAP FOR114M
$ RUN FOR114M
$ MACRO/NOLIST FOR114
$ LINK/NOMAP FOR114,FOR114/OPTIONS
$ ! Through a procedure with /OUTPUT, so that SYS$OUTPUT is a process-permanent file.
$ @FOR114B/OUTPUT=FOR114-VAX.TXT
$ SHOW SYMBOL $STATUS
$ SHOW LOGICAL FOR$CONVERT*
$ DIRECTORY/SIZE=ALL/DATE *.DAT,*.IDX
$ EXIT
`

const copyout = `! COPYOUT.CMD - copies the VAX run's output off the exchange volume.
! Written by testdata/for114/gen.go. Run from the repository root:
!
!     govax console < testdata/for114/copyout.cmd
!
MOUNT/CONTAINER="testdata/disks/for114-exchange.dsk" DUA5
COPY DUA5:[000000]FOR114-VAX.TXT "testdata/for114/vax/for114-vax.txt"/HOST
COPY DUA5:[000000]FOR114.LOG "testdata/for114/vax/for114.log"/HOST
COPY DUA5:[000000]DEF_CVT.OBJ "testdata/for114/vax/def_cvt.obj"/HOST/BINARY
DISMOUNT DUA5
`

const exchange = `! EXCHANGE.CMD - builds the probe's exchange volume with govax.
! Written by testdata/for114/gen.go. Run from the repository root:
!
!     govax console < testdata/for114/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/for114-exchange.dsk" /DEVICE=RD54 FOR114
MOUNT/CONTAINER="testdata/disks/for114-exchange.dsk"/WRITE DUA5
COPY "testdata/for114/for114.mar"/HOST DUA5:[000000]FOR114.MAR
COPY "testdata/for114/for114m.mar"/HOST DUA5:[000000]FOR114M.MAR
COPY "testdata/for114/def_cvt.mar"/HOST DUA5:[000000]DEF_CVT.MAR
COPY "testdata/for114/for114.opt"/HOST DUA5:[000000]FOR114.OPT
COPY "testdata/for114/for114.com"/HOST DUA5:[000000]FOR114.COM
COPY "testdata/for114/for114b.com"/HOST DUA5:[000000]FOR114B.COM
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
`

const defCVT = `	.TITLE	DEF_CVT	$CVTDEF's values, in the object's global symbols
; Written by testdata/for114/gen.go.
	$CVTDEF	GLOBAL
	.END
`

// cvtMessages are the CVT$_ conditions the VSI LIB$ manual lists for
// CVT$CONVERT_FLOAT, and FOR$_FLOCONFAI.
var cvtMessages = []string{"CVT$_NORMAL", "CVT$_INPCONERR", "CVT$_INVINPTYP", "CVT$_INVOPT", "CVT$_INVOUTTYP",
	"CVT$_INVVAL", "CVT$_NEGINF", "CVT$_OUTCONERR", "CVT$_OVERFLOW", "CVT$_POSINF", "CVT$_UNDERFLOW", "FOR$_FLOCONFAI"}

func messageProgram() string {
	var b strings.Builder

	b.WriteString("\t.TITLE\tFOR114M - the CVT$_ condition values and their texts\n; Written by testdata/for114/gen.go.\n")
	b.WriteString("\t.PSECT\tD,NOEXE,WRT,LONG\nCODES:\n")

	for _, m := range cvtMessages {
		fmt.Fprintf(&b, "\t.LONG\t%s\n", m)
	}

	b.WriteString("\t.LONG\t0\nNAMES:\n")

	for _, m := range cvtMessages {
		fmt.Fprintf(&b, "\t.ASCIC\t~%s~\n", m)
	}

	fmt.Fprintf(&b, "COUNT\t= %d\n", len(cvtMessages))
	b.WriteString(`ML:	.WORD	0
MB:	.BLKB	256
MBD:	.WORD	256
	.BYTE	14,1
	.ADDRESS MB
LD:	.WORD	0
	.BYTE	14,1
	.ADDRESS BF
BD:	.WORD	400
	.BYTE	14,1
	.ADDRESS BF
BF:	.BLKB	400
CTL:	.ASCID	~!AC = !XL: !AD~
	.PSECT	C,EXE,NOWRT,LONG
	.ENTRY	MAIN,^M<R2,R3,R4,R5,R6,R7,R8>
	MOVAL	CODES,R6
	MOVAB	NAMES,R7
	MOVL	#COUNT,R8
10$:	$GETMSG_S MSGID=(R6),MSGLEN=ML,BUFADR=MBD,FLAGS=#15
	MOVZWL	ML,R0
	PUSHAB	MB
	PUSHL	R0
	PUSHL	(R6)
	PUSHL	R7
	PUSHAB	CTL
	CALLS	#5,OUT
	MOVZBL	(R7),R0
	ADDL2	R0,R7
	INCL	R7
	ADDL2	#4,R6
	SOBGTR	R8,10$
	MOVL	#1,R0
	RET
	.ENTRY	OUT,^M<R2,R3,R4,R5>
	MOVW	#400,BD
	$FAOL_S	CTRSTR=@4(AP),OUTLEN=LD,OUTBUF=BD,PRMLST=8(AP)
	PUSHAB	LD
	CALLS	#1,G^LIB$PUT_OUTPUT
	RET
	.END	MAIN
`)

	return b.String()
}

func main() {
	p := cases()

	files := map[string]string{
		"for114.mar":   p.program(),
		"for114d.mar":  round2().program(),
		"for114m.mar":  messageProgram(),
		"def_cvt.mar":  defCVT,
		"for114.opt":   "SYS$SHARE:FORRTL/SHAREABLE\n",
		"for114.com":   com,
		"for114b.com":  "$ SET NOVERIFY\n$ RUN FOR114\n$ EXIT $STATUS\n",
		"exchange.cmd": exchange,
		"copyout.cmd":  copyout,
	}

	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			log.Fatal(err)
		}
	}

	fmt.Printf("for114.mar: %d CVT$CONVERT_FLOAT rows, %d FORRTL cases\n", p.nrow, p.n)
}

func (p *prog) program() string {
	var b strings.Builder
	partC := p.nrow > 0

	what := "Phase 114's probe: CONVERT= and CVT$CONVERT_FLOAT"
	if !partC {
		what = "Phase 114's round 2: CONVERT= in direct and keyed I/O"
	}
	fmt.Fprintf(&b, "\t.TITLE\t%s - %s\n; Written by testdata/for114/gen.go.\n", p.name, what)
	b.WriteString(runtimeData)
	b.WriteString(p.data.String())
	b.WriteString("\t.PSECT\tROWS,NOEXE,NOWRT,LONG\n")
	b.WriteString(p.rows.String())
	b.WriteString(runtimeCode)
	b.WriteString(p.subs.String())
	b.WriteString(p.code.String())
	b.WriteString("\t.ENTRY\tMAIN,^M<R2,R3,R4,R5,R6,R7,R8,R9,R10,R11>\n")
	b.WriteString("\tCALLS\t#0,L^CLEARLOG\n")
	if partC {
		fmt.Fprintf(&b, "\tPUSHAB\t%s\n\tCALLS\t#1,G^LIB$PUT_OUTPUT\n", "MPARTC")
		b.WriteString("\tCALLS\t#0,L^CVTRUN\n")
	}
	b.WriteString(p.drive.String())
	b.WriteString("\tPUSHAB\tENDM\n\tCALLS\t#1,G^LIB$PUT_OUTPUT\n\tMOVL\t#1,R0\n\tRET\n")
	b.WriteString("\t.PSECT\tD\nENDM:\t.ASCID\t~##### the end of the cases~\n")
	b.WriteString("MPARTC:\t.ASCID\t~##### C: CVT$CONVERT_FLOAT(in, intype, out, outtype, options)~\n")
	b.WriteString("\t.END\tMAIN\n")

	return b.String()
}

const runtimeData = `	$SSDEF
	$FABDEF
	$RABDEF
	$XABDEF
	$XABFHCDEF
	.PSECT	D,NOEXE,WRT,LONG
LD:	.WORD	0
	.BYTE	14,1
	.ADDRESS BF
BD:	.WORD	400
	.BYTE	14,1
	.ADDRESS BF
BF:	.BLKB	400
IQT:	.BLKB	64
IQD:	.WORD	64
	.BYTE	14,1
	.ADDRESS IQT
E1:	.BLKL	5
	.ALIGN	LONG
INB:	.BLKB	16
OUTB:	.BLKB	16
SIZES:	.BYTE	4,8,8,16,4,8,8,4,8,16
	.ALIGN	LONG
HXIN:	.BLKB	40
HXIND:	.WORD	0
	.BYTE	14,1
	.ADDRESS HXIN
HXOUT:	.BLKB	40
HXOUTD:	.WORD	0
	.BYTE	14,1
	.ADDRESS HXOUT
NSTAT:	.LONG	0
STATS:	.BLKL	32
ML:	.WORD	0
MB:	.BLKB	256
MBD:	.WORD	256
	.BYTE	14,1
	.ADDRESS MB
	.ALIGN	LONG
RB:	.BLKB	1024
RDB:	.BLKB	2048
HX:	.ASCII	/0123456789ABCDEF/
HL:	.BLKB	100
HLD:	.WORD	0
	.BYTE	14,1
	.ADDRESS HL
LOG10:	.ASCID	~FOR$CONVERT010~
LOG11:	.ASCID	~FOR$CONVERT011~
LOGX:	.ASCID	~FOR$CONVERT10~
MSHOW:	.ASCID	~=!AS r=!XL~
MCOND:	.ASCID	~=c !XL n=!UL a=!XL !XL~
MUNW:	.ASCID	~=u~
MROW:	.ASCID	~!AC in=!AS s=!XL out=!AS~
MMSG:	.ASCID	~ msg !XL !AD~
MIQT:	.ASCID	~ q48 r=!XL |!AD|~
MERRS:	.ASCID	~ errsns !SL !XL !XL !SL !XL~
MST:	.ASCID	~ stat !AS: r=!XL~
MST2:	.ASCID	~ stat !AS: org=!XB rfm=!XB mrs=!UW ebk=!UL ffb=!UW~
MRC:	.ASCID	~ rec !UL: r=!XL n=!UW~
	.ALIGN	LONG
FB2:	$FAB	FAC=<GET>,SHR=<GET,PUT,UPD,DEL>,XAB=FH2
	.ALIGN	LONG
RB2:	$RAB	FAB=FB2
	.ALIGN	LONG
FH2:	$XABFHC
	.ALIGN	LONG
`

const runtimeCode = `	.PSECT	C,EXE,NOWRT,LONG
; OUT(control, values...) writes a line.
	.ENTRY	OUT,^M<R2,R3,R4,R5>
	MOVW	#400,BD
	$FAOL_S	CTRSTR=@4(AP),OUTLEN=LD,OUTBUF=BD,PRMLST=8(AP)
	PUSHAB	LD
	CALLS	#1,G^LIB$PUT_OUTPUT
	RET
; SHOW(what, r0)
	.ENTRY	SHOW,^M<>
	PUSHL	8(AP)
	PUSHL	4(AP)
	PUSHAB	MSHOW
	CALLS	#3,OUT
	RET
; HND prints a condition, continues below severe, and unwinds from a severe one.
HND:	.WORD	^M<R2>
	MOVL	4(AP),R2
	CMPL	4(R2),#SS$_UNWIND
	BEQL	50$
	PUSHL	12(R2)
	PUSHL	8(R2)
	PUSHL	(R2)
	PUSHL	4(R2)
	PUSHAB	MCOND
	CALLS	#5,OUT
	BICL3	#^XFFFFFFF8,4(R2),R0
	CMPL	R0,#4
	BEQL	40$
	MOVL	#SS$_CONTINUE,R0
	RET
40$:	PUSHAB	MUNW
	CALLS	#1,G^LIB$PUT_OUTPUT
	$UNWIND_S
50$:	MOVL	#SS$_CONTINUE,R0
	RET
; HEXS(address, count) writes bytes in hex, 32 to a line, with an offset.
	.ENTRY	HEXS,^M<R2,R3,R4,R5,R6,R7>
	MOVL	4(AP),R2
	MOVL	8(AP),R3
	CLRL	R7
10$:	TSTL	R3
	BGTR	11$
	BRW	90$
11$:	MOVAB	HL,R4
	MOVB	#^A/ /,(R4)+
	MOVB	#^A/ /,(R4)+
	ASHL	#-8,R7,R0
	EXTZV	#4,#4,R0,R1
	MOVB	HX[R1],(R4)+
	EXTZV	#0,#4,R0,R1
	MOVB	HX[R1],(R4)+
	EXTZV	#4,#4,R7,R1
	MOVB	HX[R1],(R4)+
	EXTZV	#0,#4,R7,R1
	MOVB	HX[R1],(R4)+
	MOVB	#^A/:/,(R4)+
	MOVB	#^A/ /,(R4)+
	MOVL	#32,R5
20$:	TSTL	R3
	BLEQ	30$
	MOVZBL	(R2)+,R6
	EXTZV	#4,#4,R6,R1
	MOVB	HX[R1],(R4)+
	EXTZV	#0,#4,R6,R1
	MOVB	HX[R1],(R4)+
	DECL	R3
	INCL	R7
	SOBGTR	R5,20$
30$:	MOVAB	HL,R0
	SUBL3	R0,R4,R0
	MOVW	R0,HLD
	PUSHAB	HLD
	CALLS	#1,G^LIB$PUT_OUTPUT
	BRW	10$
90$:	RET
; HEXA(address, count, descriptor): the bytes in hex, into the descriptor's
; text, its length set.
	.ENTRY	HEXA,^M<R2,R3,R4,R5,R6>
	MOVL	4(AP),R2
	MOVL	8(AP),R3
	MOVL	12(AP),R5
	MOVL	4(R5),R4
	CLRW	(R5)
10$:	TSTL	R3
	BLEQ	90$
	MOVZBL	(R2)+,R6
	EXTZV	#4,#4,R6,R1
	MOVB	HX[R1],(R4)+
	EXTZV	#0,#4,R6,R1
	MOVB	HX[R1],(R4)+
	ADDW2	#2,(R5)
	DECL	R3
	BRB	10$
90$:	RET
; DUMPF(name): a file's attributes, and each record in hex (the first 20).
	.ENTRY	DUMPF,^M<R2,R3,R4,R5,R6,R7>
	MOVL	4(AP),R2
	MOVB	(R2),FB2+FAB$B_FNS
	MOVL	4(R2),FB2+FAB$L_FNA
	$OPEN	FAB=FB2
	BLBS	R0,10$
	PUSHL	R0
	PUSHL	R2
	PUSHAB	MST
	CALLS	#3,OUT
	RET
10$:	MOVZWL	FH2+XAB$W_FFB,-(SP)
	PUSHL	FH2+XAB$L_EBK
	MOVZWL	FB2+FAB$W_MRS,-(SP)
	MOVZBL	FB2+FAB$B_RFM,-(SP)
	MOVZBL	FB2+FAB$B_ORG,-(SP)
	PUSHL	R2
	PUSHAB	MST2
	CALLS	#7,OUT
	$CONNECT RAB=RB2
	MOVL	#1,R6
30$:	MOVW	#2048,RB2+RAB$W_USZ
	MOVAB	RDB,RB2+RAB$L_UBF
	$GET	RAB=RB2
	MOVL	R0,R7
	MOVZWL	RB2+RAB$W_RSZ,-(SP)
	PUSHL	R7
	PUSHL	R6
	PUSHAB	MRC
	CALLS	#4,OUT
	BLBC	R7,40$
	MOVZWL	RB2+RAB$W_RSZ,R3
	PUSHL	R3
	PUSHAB	RDB
	CALLS	#2,HEXS
	AOBLEQ	#20,R6,30$
40$:	$CLOSE	FAB=FB2
	RET
; RDFILL fills the read buffer with 55s.
	.ENTRY	RDFILL,^M<R2,R3,R4,R5>
	MOVC5	#0,RB,#^X55,#1024,RB
	RET
; INQC(unit keyword): INQUIRE's CONVERT= (question 48).
	.ENTRY	INQC,^M<R2,R3,R4,R5,R6>
	MOVC5	#0,IQT,#^A/*/,#64,IQT
	PUSHAB	IQD
	PUSHL	#^X430
	PUSHL	#^X00010203
	PUSHL	4(AP)
	CALLS	#4,G^FOR$INQUIRE
	PUSHAB	IQT
	PUSHL	#20
	PUSHL	R0
	PUSHAB	MIQT
	CALLS	#4,OUT
	RET
; ERRS shows FOR$ERRSNS's five values.
	.ENTRY	ERRS,^M<R2>
	MOVAL	E1,R2
	MOVL	#^X12345678,(R2)
	MOVL	#^X12345678,4(R2)
	MOVL	#^X12345678,8(R2)
	MOVL	#^X12345678,12(R2)
	MOVL	#^X12345678,16(R2)
	PUSHAL	16(R2)
	PUSHAL	12(R2)
	PUSHAL	8(R2)
	PUSHAL	4(R2)
	PUSHAL	(R2)
	CALLS	#5,G^FOR$ERRSNS
	PUSHL	16(R2)
	PUSHL	12(R2)
	PUSHL	8(R2)
	PUSHL	4(R2)
	PUSHL	(R2)
	PUSHAB	MERRS
	CALLS	#6,OUT
	RET
; CLEARLOG takes away the logical names the cases define, should an earlier
; run have left them.
	.ENTRY	CLEARLOG,^M<>
	PUSHAB	LOG10
	CALLS	#1,G^LIB$DELETE_LOGICAL
	PUSHAB	LOG11
	CALLS	#1,G^LIB$DELETE_LOGICAL
	PUSHAB	LOGX
	CALLS	#1,G^LIB$DELETE_LOGICAL
	RET
; CVTRUN calls CVT1 for each row of CVTTAB, then shows each status's text.
	.ENTRY	CVTRUN,^M<R2,R3,R4,R5,R6,R7>
	MOVAL	CVTTAB,R6
10$:	MOVL	(R6)+,R0
	BEQL	20$
	PUSHL	R0
	CALLS	#1,CVT1
	BRB	10$
20$:	CLRL	R6
30$:	CMPL	R6,NSTAT
	BGEQ	90$
	$GETMSG_S MSGID=STATS[R6],MSGLEN=ML,BUFADR=MBD,FLAGS=#15
	MOVZWL	ML,R0
	PUSHAB	MB
	PUSHL	R0
	PUSHL	STATS[R6]
	PUSHAB	MMSG
	CALLS	#4,OUT
	INCL	R6
	BRB	30$
90$:	RET
; CVT1(row): one call of CVT$CONVERT_FLOAT. A row is the input type, the output
; type, the options, the argument count (bit 8: the output is the input), 16
; bytes of input, and its title, an .ASCIC.
	.ENTRY	CVT1,^M<R2,R3,R4,R5,R6,R7,R8>
	MOVAB	HND,(FP)
	MOVL	4(AP),R6
	MOVC5	#0,OUTB,#^X55,#16,OUTB
	MOVC3	#16,16(R6),INB
	MOVZBL	12(R6),R8
	MOVAB	OUTB,R2
	BBC	#8,12(R6),5$
	MOVAB	INB,R2
5$:	PUSHAB	HXIND
	MOVL	#16,R0
	CMPL	(R6),#9
	BGTRU	6$
	MOVL	(R6),R1
	MOVZBL	SIZES[R1],R0
6$:	PUSHL	R0
	PUSHAB	INB
	CALLS	#3,HEXA
	CMPL	R8,#5
	BLSS	10$
	PUSHL	8(R6)
10$:	PUSHL	4(R6)
	PUSHL	R2
	PUSHL	(R6)
	PUSHAB	INB
	CALLS	R8,G^CVT$CONVERT_FLOAT
	MOVL	R0,R7
	PUSHL	R7
	CALLS	#1,NOTE
	PUSHAB	HXOUTD
	MOVL	#16,R0
	CMPL	4(R6),#9
	BGTRU	20$
	MOVL	4(R6),R1
	MOVZBL	SIZES[R1],R0
20$:	PUSHL	R0
	PUSHL	R2
	CALLS	#3,HEXA
	PUSHAB	HXOUTD
	PUSHL	R7
	PUSHAB	HXIND
	PUSHAB	32(R6)
	PUSHAB	MROW
	CALLS	#5,OUT
	RET
; NOTE(status) keeps a status the first time it's seen, up to 32.
	.ENTRY	NOTE,^M<>
	MOVL	4(AP),R0
	CLRL	R1
10$:	CMPL	R1,NSTAT
	BGEQ	20$
	CMPL	STATS[R1],R0
	BEQL	90$
	INCL	R1
	BRB	10$
20$:	CMPL	R1,#32
	BGEQ	90$
	MOVL	R0,STATS[R1]
	INCL	NSTAT
90$:	RET
; CLEAN closes units 10 and 11 after each case, saying nothing.
CLH:	.WORD	^M<>
	MOVL	4(AP),R0
	CMPL	4(R0),#SS$_UNWIND
	BEQL	50$
	$UNWIND_S
50$:	MOVL	#SS$_CONTINUE,R0
	RET
	.ENTRY	CLEAN,^M<R2>
	MOVAB	CLH,(FP)
	MOVL	#10,R2
10$:	ASHL	#16,R2,R0
	BISL2	#^X0101,R0
	PUSHL	#^X00010203
	PUSHL	R0
	CALLS	#2,G^FOR$CLOSE
	AOBLEQ	#11,R2,10$
	RET
`

// ----------------------------------------------------------------------------
// Round 2 (subtask 6): direct and keyed I/O the probe's F6 and F7 left out, run
// on VMS's FORRTL over govax (its CVT$CONVERT_FLOAT VMS's, part C's rows), so
// what FORRTL does with them is FTNRTL's requirement.

const oRel = 2

// rewrite is one unformatted REWRITE of the items.
func (p *prog) rewrite(u int, items []item) {
	p.stmt(func() {
		p.call("FOR$REWRITE_SU", false, fmt.Sprintf("#%d", u))

		for _, it := range items {
			p.call("FOR$"+it.entry, false, "&"+p.writeArg(it))
		}

		p.call("FOR$IO_END", true)
	})
}

func round2() *prog {
	p := newProg("FOR114D")

	fmt.Fprintf(&p.data, "\t.ALIGN\tLONG\nCVTTAB:\t.LONG\t0\nASVL:\t.LONG\t0\n")

	lng := func(v int) item { return scalar("IO_L_R", fmt.Sprintf(".LONG\t%d", v), 4) }
	flt := func(s string) item { return scalar("IO_F_R", ".F_FLOATING\t"+s, 4) }
	dbl := func(s string) item { return scalar("IO_D_R", ".D_FLOATING\t"+s, 8) }
	reserved := scalar("IO_F_R", ".LONG\t^X00008000", 4)
	lf := []item{scalar("IO_L_R", "", 4), scalar("IO_F_R", "", 4)}
	define := func(u, m, n int) {
		p.call("FOR$DEF_FILE", true, fmt.Sprintf("#%d", u), fmt.Sprintf("#%d", m), fmt.Sprintf("#%d", n), "&ASVL")
	}
	key := func(p *prog) kw {
		l := p.datum(fmt.Sprintf(".WORD\t0,3\n\t.LONG\t%d,1,4", tInt))
		return kw{fmt.Sprintf("#^X%02X%02X", mLongVal, kKey), "&" + l}
	}
	intKey := func(p *prog, v int) string {
		b := p.datum(fmt.Sprintf(".LONG\t%d", v))
		return p.datum(fmt.Sprintf(".WORD\t4\n\t.BYTE\t8,1\n\t.ADDRESS %s", b))
	}
	keyed := func(k int, items []item) {
		p.readWith(func() {
			p.call("FOR$READ_KU", false, "#10", "&"+intKey(p, k), "#0", "#0")
		}, items)
	}
	text := func(s string) item { return item{entry: "IO_T_DS", dir: ".ASCII\t~" + s + "~", size: 4} }
	rdText := []item{scalar("IO_L_R", "", 4), {entry: "IO_T_DS", size: 4}}

	p.section("D1: DEFINE FILE and FOR$CONVERTnnn")

	p.kase("BIG_ENDIAN from FOR$CONVERT011: a direct WRITE and READ", func() {
		p.setLog("FOR$CONVERT011", "BIG_ENDIAN")
		define(11, 4, 4)
		p.write(11, 2, []item{lng(0x12345678), flt("1.5")})
		p.inq(11)
		p.read(11, 2, lf)
		p.closeU(11)
		p.dump("FOR011.DAT")
		p.delLog("FOR$CONVERT011")
	})
	p.kase("FOR$CONVERT011 defined after DEFINE FILE, before the first WRITE", func() {
		define(11, 4, 2)
		p.setLog("FOR$CONVERT011", "LITTLE_ENDIAN")
		p.write(11, 1, []item{flt("1.5")})
		p.inq(11)
		p.closeU(11)
		p.dump("FOR011.DAT")
		p.delLog("FOR$CONVERT011")
	})
	p.kase("FOR$CONVERT011 JUNK: the first WRITE", func() {
		p.setLog("FOR$CONVERT011", "JUNK")
		define(11, 4, 2)
		p.write(11, 1, []item{flt("1.5")})
		p.errs()
		p.delLog("FOR$CONVERT011")
	})
	p.kase("IBM from FOR$CONVERT011: a READ first, of a file written as bytes", func() {
		p.open(11, file(p, "FOR011.DAT"), form(fUnf), acc(aDirect), recl(1), stat(sNew))
		p.write(11, 1, []item{bytesItem([]byte{0x41, 0x18, 0, 0})})
		p.closeU(11)
		p.setLog("FOR$CONVERT011", "IBM")
		define(11, 4, 2)
		p.read(11, 1, []item{scalar("IO_F_R", "", 4)})
		p.inq(11)
		p.closeU(11)
		p.delLog("FOR$CONVERT011")
	})

	p.kase("FOR$CONVERT011 JUNK: a WRITE, then the name deleted and a second WRITE", func() {
		p.setLog("FOR$CONVERT011", "JUNK")
		define(11, 4, 2)
		p.write(11, 1, []item{flt("1.5")})
		p.delLog("FOR$CONVERT011")
		p.write(11, 2, []item{flt("2.5")})
		p.errs()
		p.inq(11)
		p.closeU(11)
		p.dump("FOR011.DAT")
	})
	p.kase("DEFINE FILE of records of no length: a WRITE, then a second", func() {
		define(11, 4, 0)
		p.write(11, 1, []item{flt("1.5")})
		p.errs()
		p.write(11, 2, []item{flt("2.5")})
		p.errs()
	})
	p.kase("DEFINE FILE, a CLOSE before any statement, then an OPEN", func() {
		define(11, 4, 2)
		p.closeU(11)
		p.open(11, file(p, "D1.DAT"), form(fUnf), stat(sNew))
		p.inq(11)
	})

	p.section("D2: relative files")

	p.kase("IBM: a relative file's direct WRITE and READ", func() {
		p.open(10, file(p, "R1.DAT"), form(fUnf), org(oRel), acc(aDirect), recl(3), conv(cIBM), stat(sNew))
		p.write(10, 3, []item{flt("1.5"), dbl("2.5")})
		p.read(10, 3, []item{scalar("IO_F_R", "", 4), scalar("IO_D_R", "", 8)})
		p.read(10, 1, []item{scalar("IO_F_R", "", 4), scalar("IO_D_R", "", 8)})
		p.errs()
		p.closeU(10)
		p.dump("R1.DAT")
	})
	p.kase("BIG_ENDIAN: a direct WRITE that fails, then its record read", func() {
		p.open(10, file(p, "R2.DAT"), form(fUnf), org(oRel), acc(aDirect), recl(2), conv(cBig), stat(sNew))
		p.write(10, 2, []item{lng(7), reserved})
		p.errs()
		p.read(10, 2, lf)
		p.write(10, 1, []item{lng(1), flt("1.5")})
		p.closeU(10)
		p.dump("R2.DAT")
	})

	p.section("D3: REWRITE")

	p.kase("BIG_ENDIAN: a relative record read and rewritten", func() {
		p.open(10, file(p, "R3.DAT"), form(fUnf), org(oRel), acc(aDirect), recl(2), conv(cBig), stat(sNew))
		p.write(10, 1, []item{lng(1), flt("1.5")})
		p.write(10, 2, []item{lng(2), flt("2.5")})
		p.read(10, 1, lf)
		p.rewrite(10, []item{lng(7), flt("3.0")})
		p.read(10, 1, lf)
		p.read(10, 2, lf)
		p.closeU(10)
		p.dump("R3.DAT")
	})
	p.kase("BIG_ENDIAN: a relative REWRITE that fails", func() {
		p.open(10, file(p, "R4.DAT"), form(fUnf), org(oRel), acc(aDirect), recl(2), conv(cBig), stat(sNew))
		p.write(10, 1, []item{lng(1), flt("1.5")})
		p.read(10, 1, lf)
		p.rewrite(10, []item{lng(7), reserved})
		p.errs()
		p.rewrite(10, []item{lng(8), flt("4.0")})
		p.read(10, 1, lf)
		p.closeU(10)
		p.dump("R4.DAT")
	})
	p.kase("BIG_ENDIAN: a sequential FIX file's direct record rewritten", func() {
		p.open(10, file(p, "S1.DAT"), form(fUnf), acc(aDirect), recl(2), conv(cBig), stat(sNew))
		p.write(10, 1, []item{lng(1), flt("1.5")})
		p.read(10, 1, lf)
		p.rewrite(10, []item{lng(7), flt("3.0")})
		p.read(10, 1, lf)
		p.closeU(10)
		p.dump("S1.DAT")
	})
	p.kase("BIG_ENDIAN: an indexed record read by key and rewritten", func() {
		kws := []kw{file(p, "K2.IDX"), form(fUnf), org(oIdx), acc(aKeyed), recl(2), key(p), conv(cBig)}
		p.open(10, append(kws, stat(sNew))...)
		p.write(10, 0, []item{lng(1), text("ONE ")})
		p.write(10, 0, []item{lng(2), text("TWO ")})
		keyed(16777216, rdText)
		p.rewrite(10, []item{lng(1), text("UNO ")})
		keyed(16777216, rdText)
		keyed(33554432, rdText)
		p.rewrite(10, []item{lng(3), text("TRES")})
		p.errs()
		p.closeU(10)
		p.dump("K2.IDX")
	})
	p.kase("LITTLE_ENDIAN: an indexed REWRITE that fails", func() {
		kws := []kw{file(p, "K3.IDX"), form(fUnf), org(oIdx), acc(aKeyed), recl(2), key(p), conv(cLittle)}
		p.open(10, append(kws, stat(sNew))...)
		p.write(10, 0, []item{lng(1), flt("1.5")})
		p.write(10, 0, []item{lng(2), flt("2.5")})
		keyed(1, lf)
		p.rewrite(10, []item{lng(1), reserved})
		p.errs()
		p.read(10, 0, lf)
		keyed(1, lf)
		p.closeU(10)
		p.dump("K3.IDX")
	})

	p.section("D4: a keyed READ that fails")

	p.kase("LITTLE_ENDIAN: a keyed READ of a record holding an infinity, then the next", func() {
		kws := []kw{file(p, "K4.IDX"), form(fUnf), org(oIdx), acc(aKeyed), recl(2), key(p)}
		p.open(10, append(kws, stat(sNew))...)
		p.write(10, 0, []item{lng(1), bytesItem([]byte{0, 0, 0x80, 0x7F})})
		p.write(10, 0, []item{lng(2), bytesItem([]byte{0, 0, 0xC0, 0x3F})})
		p.closeU(10)
		p.open(10, append(kws, conv(cLittle), stat(sOld))...)
		keyed(1, lf)
		p.errs()
		p.read(10, 0, lf)
		p.closeU(10)
	})

	return p
}
