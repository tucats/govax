package mthfn

import "github.com/tucats/govax/internal/mthrtl/mthfn/mthtest"

// The helpers this package's tests share with others' (mthtest), by the
// names the tests use.
var (
	allFormats          = mthtest.AllFormats
	closeTo             = mthtest.CloseTo
	decimal             = mthtest.Decimal
	expectRounded       = mthtest.ExpectRounded
	formatExponents     = mthtest.FormatExponents
	halfReferencePi     = mthtest.HalfReferencePi
	randomValue         = mthtest.RandomValue
	referenceAtan       = mthtest.ReferenceAtan
	referenceAtan2      = mthtest.ReferenceAtan2
	referenceCosh       = mthtest.ReferenceCosh
	referenceExp        = mthtest.ReferenceExp
	referenceLog        = mthtest.ReferenceLog
	referenceRounded    = mthtest.ReferenceRounded
	referenceSinCos     = mthtest.ReferenceSinCos
	referenceSinh       = mthtest.ReferenceSinh
	smallest            = mthtest.Smallest
	value               = mthtest.Value
	referencePi         = mthtest.ReferencePi
	referencePolynomial = mthtest.ReferencePolynomial
	referenceTaylor     = mthtest.ReferenceTaylor
)

const referenceBits = mthtest.ReferenceBits
