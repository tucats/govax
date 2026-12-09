package corevms

import "errors"

// LIB$FIND_IMAGE_SYMBOL's side of image activation (docs/planning/PHASE-158
// - rounding out LIB.md, subtask 3). The routine itself is librtl's, and the
// activator is the console's (internal/machine), which corevms can't import:
// System.FindImageSymbol joins them, and these are what passes between.

// ImageSymbol is what System.FindImageSymbol found: the symbol's value, and
// the initialization routines of the images the call activated, which the
// caller runs before it returns.
type ImageSymbol struct {
	// Value is the symbol's value: a relocatable symbol's address in the
	// image as it was activated, a constant's value as the image defines
	// it.
	Value uint32

	// Inits are the addresses of the LIB$INITIALIZE routines of the
	// images this call activated (each image's IHA$L_INISHR), in the
	// order the images were activated. A call that activated nothing has
	// none.
	Inits []uint32
}

// ErrSymbolNotFound is System.FindImageSymbol's answer for an image that
// hasn't the symbol: LIB$_KEYNOTFOU, as VMS 7.1 gives it.
var ErrSymbolNotFound = errors.New("symbol not found in the image")

// ImageActivationError is an image System.FindImageSymbol couldn't activate:
// Spec is the file specification it tried, for LIB$_ACTIMAGE's message, and
// Err why (StartupStatus gives its condition value).
type ImageActivationError struct {
	Spec string
	Err  error
}

func (e *ImageActivationError) Error() string {
	return "error activating image " + e.Spec + ": " + e.Err.Error()
}

func (e *ImageActivationError) Unwrap() error { return e.Err }
