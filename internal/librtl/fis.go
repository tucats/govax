package librtl

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmsdef"
)

// libFindImageSymbol is LIB$FIND_IMAGE_SYMBOL (the 5.0 LIB$ manual's
// LIB-160 and the VSI LIB$ manual; docs/planning/PHASE-158, subtask 3):
//
//	LIB$FIND_IMAGE_SYMBOL filename ,symbol ,symbol-value
//	                      [,image-name] [,flags]
//
// filename.rt.dx, symbol.rt.dx, symbol-value.wl.r, image-name.rt.dx,
// flags.rlu.v. It activates the shareable image filename, if this image
// hasn't yet, and writes the value of its universal symbol symbol to
// symbol-value. image-name is the default file specification the image is
// found with, SYS$SHARE:.EXE when it is left off. The activation is the
// console's (System.FindImageSymbol, internal/machine's imagesymbol.go),
// which says how the image is found and placed, and what a symbol's value
// is.
//
// What the manuals leave open is as VMS 7.1 does it (testdata/lib158's
// rounds 1 and 2; the phase doc's V.2 to V.10 and V.20 to V.22, D.6 and
// D.14; TestLib158FindImageSymbolOracle):
//
//   - The symbol is uppercased unless flags has LIB$M_FIS_MIXEDCASE (bit
//     4), which VMS 7.1 takes though its manual has no flags argument.
//   - A file name with a device, directory, type, or version in it (any of
//     `: [ < ; .`) is SS$_IVLOGNAM, signaled without arguments.
//   - A symbol the image hasn't is LIB$_KEYNOTFOU at error severity
//     (0x001582FA, not the definition's severe 0x001582FC), signaled
//     without arguments.
//   - An image that can't be activated is LIB$_ACTIMAGE with the file
//     specification RMS tried last, ending in its version's `;`, then the
//     reason, RMS$_FNF for a file that isn't there, with no STV.
//   - Each error is signaled and, if a handler continues, returned, and
//     symbol-value isn't written. A failed activation returns its reason,
//     RMS$_FNF and not LIB$_ACTIMAGE (testdata/msg214b's H02). Success is
//     SS$_NORMAL.
//   - The argument count isn't checked: with two arguments the value is
//     written through whatever the argument list's third longword holds.
//   - An image it activates runs its LIB$INITIALIZE routines then, once,
//     each called with one argument, the init coroutine (V.37): here, as
//     RUN's driver calls a shareable image's (internal/machine's
//     buildDriver), with its initialization list, which govax's
//     LIB$INITIALIZE passes on with the init coroutine in its place.
//
// The manual says ASTs are disabled while the routine runs; govax's
// activation is one step of Go code, which no AST can interrupt, but an
// initialization routine runs with ASTs as the program left them
// (unconfirmed whether VMS's run with them disabled).
func libFindImageSymbol(env *corevms.Environment, argv []uint32) (uint32, error) {
	file, err := readString(env, arg(argv, 0))
	if err != nil {
		return stringFailure(env, err)
	}

	symbol, err := readString(env, arg(argv, 1))
	if err != nil {
		return stringFailure(env, err)
	}

	var defaultSpec string

	if d := arg(argv, 3); d != 0 {
		if defaultSpec, err = readString(env, d); err != nil {
			return stringFailure(env, err)
		}
	}

	if arg(argv, 4)&fisMixedCase == 0 {
		symbol = strings.ToUpper(symbol)
	}

	if strings.ContainsAny(file, ":[<;.") {
		return env.SignalFailure([]uint32{ssIvLogNam}, ssIvLogNam)
	}

	if env.FindImageSymbol == nil {
		return ssUnsupported, nil
	}

	found, err := env.FindImageSymbol(env, file, defaultSpec, symbol)

	// The images it activated are initialized first, whether or not the
	// symbol was found.
	for _, routine := range found.Inits {
		if err := initializeImage(env, routine); err != nil {
			return 0, err
		}
	}

	var activation *corevms.ImageActivationError

	switch {
	case errors.As(err, &activation):
		desc, serr := stackString(env, activation.Spec)
		if serr != nil {
			return memoryFault(env, writing(serr))
		}

		reason := corevms.StartupStatus(activation.Err)

		// A handler that continues the signal lets the routine return,
		// and its status is then the reason's: with no handler of its
		// own a program got RMS$_FNF in R0, after the catch-all handler
		// had shown both messages (testdata/msg214b's H02).
		return env.SignalFailure([]uint32{libActImage, 1, desc, reason}, reason)

	case errors.Is(err, corevms.ErrSymbolNotFound):
		return env.SignalFailure([]uint32{fisKeyNotFound}, fisKeyNotFound)

	case err != nil:
		return 0, err
	}

	// With fewer than three arguments, the cell is whatever the argument
	// list's third longword holds (V.9).
	cell := arg(argv, 2)
	if len(argv) < 3 {
		c := env.CPU()
		if cell, err = env.Memory().LoadLongword(c, c.GPR(registers.AP)+12); err != nil {
			return memoryFault(env, err)
		}
	}

	if err := env.Memory().StoreLongword(env.CPU(), cell, found.Value); err != nil {
		return memoryFault(env, writing(err))
	}

	return ssNormal, nil
}

// initializeImage calls an activated image's initialization routine,
// LIB$INITIALIZE's entry, with one argument, the address of its
// initialization list (the routine, then 0, as a shareable image's list
// ends with no main program), which goes on the stack below SP for the
// call.
func initializeImage(env *corevms.Environment, routine uint32) error {
	c, mem := env.CPU(), env.Memory()

	sp := c.GPR(registers.SP)
	list := sp - 8

	for i, v := range []uint32{routine, 0} {
		if err := mem.StoreLongword(c, list+4*uint32(i), v); err != nil {
			return err
		}
	}

	c.SetGPR(registers.SP, list)
	_, err := env.Callback(routine, list)
	c.SetGPR(registers.SP, sp)

	return err
}

// LIB$FIND_IMAGE_SYMBOL's flags and statuses.
var (
	// fisMixedCase is LIB$M_FIS_MIXEDCASE: look the symbol up as given.
	fisMixedCase = uint32(0x10)

	libActImage = vmsdef.LibrarySymbols["LIB$_ACTIMAGE"]

	// fisKeyNotFound is LIB$_KEYNOTFOU at error severity, as VMS 7.1
	// signals it (V.2).
	fisKeyNotFound = libKeyNotFou&^7 | 2
)
