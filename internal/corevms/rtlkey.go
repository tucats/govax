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
	"MOUNTSHR",
	"DISMNTSHR",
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
			r0, handled, err := env.Shim(code)
			if err == nil {
				r0, err = env.handToStub(r0)
			}

			return r0, handled, err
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
			handled, err := env.JSBShim(code)
			if err == nil {
				_, err = env.handToStub(env.cpu.GPR(registers.R0))
			}

			return handled, err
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

// A library can raise its routines' conditions in its own VAX code,
// rather than have govax raise them where the routine is. MTHRTL does,
// as VMS's does: a condition of its own (MTH$_SQUROONEG, a square root
// of a negative number) is raised by an error routine of the library's,
// which calls LIB$SIGNAL, so the caller's handler sees two library
// frames whether the routine was reached by CALLS or by JSB
// (docs/planning/PHASE-175 - RTL images.md, B.12). Such a library's stub
// follows its XFC with a BVS to its error path:
//
//	.ENTRY  MTH$SQRT,^M<>
//	MOVL    #key,R0
//	XFC     #XFC$RTLSHIM
//	BVS     10$             ; the routine left a condition
//	RET
//	10$: CALLS #3,MTH$$SIGNAL ; the condition's argument list is pushed
//	RET
//
// The routine calls SignalFromStub instead of SignalFailure. When its
// stub has the BVS, the XFC returns with V set, the condition's signal
// arguments pushed on the stack (the argument list LIB$SIGNAL is to be
// called with), and R0 and R1 the values a handler that continues gives
// the caller. On every other return V is clear.

// stubCondition is a condition a routine left for its stub to raise: the
// signal arguments, and the R0 and R1 a handler that continues gives.
type stubCondition struct {
	argv   []uint32
	r0, r1 uint32
}

// bvs is the opcode of BVS, which the stub of a library that raises its
// routines' conditions has right after its XFC.
const bvs = 0x1D

// SignalFromStub signals the condition argv describes (the condition
// value, then its message's arguments), as SignalFailure does, with r0
// and the CPU's R1 the registers a handler that continues gives the
// routine's caller. But when the routine was reached through a stub
// that raises the condition itself (its XFC followed by BVS), it leaves
// the condition for the stub instead, and returns r0.
func (env *Environment) SignalFromStub(argv []uint32, r0 uint32) (uint32, error) {
	if !env.inLibrary || !env.stubRaises() {
		return env.SignalFailure(argv, r0)
	}

	env.stubCondition = &stubCondition{
		argv: slices.Clone(argv),
		r0:   r0,
		r1:   env.cpu.GPR(registers.R1),
	}

	return r0, nil
}

// stubRaises reports whether the instruction after the running XFC (at
// PC, the XFC done) is a BVS: whether the stub raises a condition its
// routine leaves.
func (env *Environment) stubRaises() bool {
	op, err := env.mem.LoadByte(env.cpu, env.cpu.GPR(registers.PC))

	return err == nil && op == bvs
}

// handToStub finishes a routine its library's stub reached: when the
// routine left a condition (SignalFromStub), its arguments go on the
// stack, last first, R1 gets the value a handler that continues gives,
// and V is set; the returned R0 is that value's R0. Otherwise r0 is
// returned as it is, V cleared for a stub that tests it.
func (env *Environment) handToStub(r0 uint32) (uint32, error) {
	pending := env.stubCondition
	env.stubCondition = nil

	// Only a stub that tests V is told by it: any other's routine keeps
	// the condition codes it left.
	if pending == nil && !env.stubRaises() {
		return r0, nil
	}

	psl := env.cpu.PSL()
	psl.SetV(pending != nil)
	env.cpu.SetPSL(psl)

	if pending == nil {
		return r0, nil
	}

	sp := env.cpu.GPR(registers.SP)

	for i := len(pending.argv) - 1; i >= 0; i-- {
		sp -= 4
		if err := env.mem.StoreLongword(env.cpu, sp, pending.argv[i]); err != nil {
			return r0, err
		}
	}

	env.cpu.SetGPR(registers.SP, sp)
	env.cpu.SetGPR(registers.R0, pending.r0)
	env.cpu.SetGPR(registers.R1, pending.r1)

	return pending.r0, nil
}
