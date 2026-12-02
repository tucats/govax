//go:build ignore

// Command gen writes testdata/pli135/cmplx135.mar, Phase 135's probe P2
// (testdata/pli135/README.md): a MACRO program whose table holds pairs of
// G_floating complex numbers, 64 random ones and 32 whose products nearly
// cancel (a.re*b.re close to a.im*b.im), the case a product rounded twice
// gets wrong. Run it from the repository root:
//
//	go run testdata/pli135/gen.go
package main

import (
	"fmt"
	"log"
	"math"
	"math/big"
	"math/rand"
	"os"
	"strings"

	"github.com/tucats/govax/internal/vaxfloat"
)

// longwords is a float64's G_floating bits as two longwords, in memory
// order.
func longwords(x float64) (uint32, uint32) {
	b, err := vaxfloat.Pack(vaxfloat.G, vaxfloat.FromBig(new(big.Float).SetFloat64(x)))
	if err != nil {
		log.Fatalf("%g: %v", x, err)
	}

	return uint32(b.Lo), uint32(b.Lo >> 32)
}

func main() {
	r := rand.New(rand.NewSource(135))

	// value is a random number of either sign, its magnitude from 2**-20 to
	// 2**20, with a full 53-bit fraction.
	value := func() float64 {
		x := (1 + r.Float64()) * math.Ldexp(1, r.Intn(41)-20)
		if r.Intn(2) == 0 {
			x = -x
		}

		return x
	}

	var pairs [][4]float64

	for range 64 {
		pairs = append(pairs, [4]float64{value(), value(), value(), value()})
	}

	for i := range 32 {
		// a.re*b.re - a.im*b.im nearly 0: a.re = a.im*b.im/b.re, nudged
		// by a few units in its last place.
		aim, bre, bim := value(), value(), value()
		are := aim * bim / bre

		for range i % 5 {
			are = math.Nextafter(are, math.Inf(1))
		}

		pairs = append(pairs, [4]float64{are, aim, bre, bim})
	}

	var b strings.Builder

	b.WriteString(`	.TITLE	CMPLX135 - complex products and quotients
	.IDENT	/V1.0/
;
; Phase 135's probe P2 (testdata/pli135/README.md), written by
; testdata/pli135/gen.go. For each pair a, b of G_floating complex numbers
; in PAIRS, OTS$MULCG_R3(a, b) and OTS$DIVCG_R3(a, b): each result's four
; longwords, R0 to R3 (the real part, then the imaginary), in hex:
;
;	M nn xxxxxxxx xxxxxxxx xxxxxxxx xxxxxxxx	a*b
;	D nn xxxxxxxx xxxxxxxx xxxxxxxx xxxxxxxx	a/b
;	E nn						the pairs done
;
; Both routines take a and b by value, eight longwords (a's real and
; imaginary parts, then b's), and return in R0 to R3.
;
	$SSDEF

	.PSECT	DATA,NOEXE,WRT,LONG
MCTL:	.ASCID	/M !UL !XL !XL !XL !XL/
DCTL:	.ASCID	/D !UL !XL !XL !XL !XL/
ECTL:	.ASCID	/E !UL/
RES:	.BLKL	4			; a result's R0 to R3
LD:	.WORD	0			; a line's descriptor, as $FAO made it
	.BYTE	14,1
	.ADDRESS BF
BD:	.WORD	80			; the line buffer's descriptor
	.BYTE	14,1
	.ADDRESS BF
BF:	.BLKB	80
`)
	fmt.Fprintf(&b, "COUNT\t= %d\t\t\t; the pairs\n", len(pairs))
	b.WriteString("PAIRS:\t\t\t\t\t; a.re, a.im, b.re, b.im: longwords in memory order\n")

	for i, p := range pairs {
		fmt.Fprintf(&b, "\t\t\t\t\t; pair %d: (%.17g, %.17g) and (%.17g, %.17g)\n", i, p[0], p[1], p[2], p[3])

		for _, x := range p {
			lo, hi := longwords(x)
			fmt.Fprintf(&b, "\t.LONG\t^X%08X,^X%08X\n", lo, hi)
		}
	}

	b.WriteString(`
	.PSECT	CODE,EXE,NOWRT,LONG
	.ENTRY	START,^M<R2,R3,R4,R5,R6,R7>
	MOVAL	PAIRS,R6		; the pair
	CLRL	R7			; its number
10$:	CMPL	R7,#COUNT
	BGEQ	90$
	MOVL	#7,R4			; a and b's eight longwords, the last
20$:	PUSHL	(R6)[R4]		;  pushed first (the index counts
	SOBGEQ	R4,20$			;  longwords: it is scaled by 4)
	CALLS	#8,G^OTS$MULCG_R3
	MOVQ	R0,RES
	MOVQ	R2,RES+8
	PUSHAB	MCTL
	BSBW	PUT
	MOVL	#7,R4
30$:	PUSHL	(R6)[R4]
	SOBGEQ	R4,30$
	CALLS	#8,G^OTS$DIVCG_R3
	MOVQ	R0,RES
	MOVQ	R2,RES+8
	PUSHAB	DCTL
	BSBW	PUT
	ADDL2	#32,R6
	INCL	R7
	BRB	10$
90$:	$FAO_S	CTRSTR=ECTL,OUTLEN=LD,OUTBUF=BD,P1=R7
	PUSHAQ	LD
	CALLS	#1,G^LIB$PUT_OUTPUT
	MOVL	#SS$_NORMAL,R0
	RET
;
; PUT: the line of the control string whose address is on the stack (under
; the return address): the pair's number and RES's four longwords.
;
PUT:	MOVL	4(SP),R0
	$FAO_S	CTRSTR=(R0),OUTLEN=LD,OUTBUF=BD,P1=R7,P2=RES,P3=RES+4,P4=RES+8,P5=RES+12
	PUSHAQ	LD
	CALLS	#1,G^LIB$PUT_OUTPUT
	MOVL	(SP)+,(SP)		; the return address over the argument
	RSB

	.END	START
`)

	if err := os.WriteFile("testdata/pli135/cmplx135.mar", []byte(b.String()), 0o644); err != nil {
		log.Fatal(err)
	}
}
