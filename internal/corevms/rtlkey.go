package corevms

import (
	"errors"
	"fmt"
	"slices"

	"github.com/tucats/govax/internal/registers"
)

// A run-time library image (LIBRTL.EXE, MTHRTL.EXE, ...; docs/planning/
// PHASE-175 - RTL images.md) is VAX code govax links from MACRO-32
// sources. Most of its routines are still carried out in Go: the image's
// routine is a short stub whose XFC hands the Go routine a key,
//
//	.ENTRY  LIB$GET_VM,^M<>
//	MOVL    #key,R0
//	XFC     #XFC$RTLSHIM
//	RET
//
// where key names the routine by where it is, the image's number in the
// high word and the routine's transfer vector offset in the low word,
// not by a shim code (B.4). A committed image then depends only on what
// never changes, its own vector offsets, and the shim codes stay free to
// change. The shim table maps each key to its routine's code (BindKey),
// and a key with no routine runs one that signals NOTIMPL (SetMissing).

// RTLImages numbers the run-time library images: an image's number is
// its index here, the high word of its routines' keys. The images carry
// these numbers in their code, so the list only ever grows at its end,
// and no entry ever moves or is taken out (TestRTLImageNumbers). Index 0
// is no image.
var RTLImages = []string{
	"",
	"LIBRTL",
	"LIBRTL2",
	"MTHRTL",
	"LBRSHR",
	"SECURESHR",
	"SECURESHRP",
	"HFSRTL",
	"DECC$SHR",
	"CMA$TIS_SHR",
}

// RTLKey is the key of the routine at offset in library's transfer
// vector, and true, or false if library isn't a run-time library image
// or the offset doesn't fit in a key's low word.
func RTLKey(library string, offset uint32) (uint32, bool) {
	n := slices.Index(RTLImages, library)
	if n <= 0 || offset > 0xFFFF {
		return 0, false
	}

	return uint32(n)<<16 | offset, true
}

// SplitRTLKey is RTLKey turned around: the library and offset key
// names, and true, or false for a key of no library.
func SplitRTLKey(key uint32) (string, uint32, bool) {
	n := int(key >> 16)
	if n <= 0 || n >= len(RTLImages) {
		return "", 0, false
	}

	return RTLImages[n], key & 0xFFFF, true
}

// RTLKeyName is the text a message names key's routine by when there is
// no routine: "LIBRTL+^X478".
func RTLKeyName(key uint32) string {
	library, offset, ok := SplitRTLKey(key)
	if !ok {
		return fmt.Sprintf("key ^X%X", key)
	}

	return fmt.Sprintf("%s+^X%X", library, offset)
}

// BindKey makes key name the routine registered under code, so that
// XFC$RTLSHIM (or XFC$RTLJSB) with key runs it.
func (t *ShimTable) BindKey(key, code uint32) {
	if t.keys == nil {
		t.keys = map[uint32]uint32{}
	}

	t.keys[key] = code
}

// KeyCode returns the code key is bound to, and true, or false for an
// unbound key.
func (t *ShimTable) KeyCode(key uint32) (uint32, bool) {
	code, ok := t.keys[key]

	return code, ok
}

// SetMissing gives the table the routines a key with none behind it
// runs: call's for XFC$RTLSHIM, jsb's for XFC$RTLJSB, each given the
// key. They signal NOTIMPL (librtl's NotImplemented); this package can't
// import librtl, which imports it.
func (t *ShimTable) SetMissing(call func(key uint32) ShimFunc, jsb func(key uint32) JSBShimFunc) {
	t.missingCall, t.missingJSB = call, jsb
}

// errNoMissingRoutine is RTLShim's error when a key has no routine and
// the table was given no SetMissing routines, a setup mistake.
var errNoMissingRoutine = errors.New("corevms: no routine for a run-time library key, and no NOTIMPL routine")

// RTLShim implements cpu.SystemServices' XFC$RTLSHIM: Shim for the CALL
// routine key names. A callback's return to the XFC continues its
// routine, as with XFC$SHIM, whatever R0 holds. A key of a run-time
// library with no CALL routine bound runs the table's missing routine,
// which signals NOTIMPL; a key of no library isn't handled.
func (env *Environment) RTLShim(key uint32) (uint32, bool, error) {
	defer env.enterLibrary()()

	if call := env.returningShimCall(); call != nil {
		r0, err := env.resumeShimCall(call, env.cpu.GPR(registers.R0))

		return r0, true, err
	}

	if code, ok := env.shims.KeyCode(key); ok {
		if _, ok := env.shims.Lookup(code); ok {
			return env.Shim(code)
		}
	}

	if _, _, ok := SplitRTLKey(key); !ok {
		return 0, false, nil
	}

	if env.shims.missingCall == nil {
		return 0, true, errNoMissingRoutine
	}

	argv, err := readArgs(env.cpu, env.mem, env.cpu.GPR(registers.AP))
	if err != nil {
		return 0, true, err
	}

	r0, err := callHandler(env.shims.missingCall(key), env, argv)
	env.enterWait(errors.Is(err, ErrWait))

	return r0, true, err
}

// RTLJSBShim implements cpu.SystemServices' XFC$RTLJSB: JSBShim for the
// JSB routine key names, or the table's missing JSB routine.
func (env *Environment) RTLJSBShim(key uint32) (bool, error) {
	defer env.enterLibrary()()

	if code, ok := env.shims.KeyCode(key); ok {
		if _, ok := env.shims.LookupJSB(code); ok {
			return env.JSBShim(code)
		}
	}

	if _, _, ok := SplitRTLKey(key); !ok {
		return false, nil
	}

	if env.shims.missingJSB == nil {
		return true, errNoMissingRoutine
	}

	return env.runJSB(env.shims.missingJSB(key))
}

// enterLibrary marks a routine its library's image reached as running
// (Environment.inLibrary), and returns the function that puts the mark
// back as it was, for a defer.
func (env *Environment) enterLibrary() func() {
	was := env.inLibrary
	env.inLibrary = true

	return func() { env.inLibrary = was }
}
