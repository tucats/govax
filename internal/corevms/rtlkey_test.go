package corevms

import (
	"slices"
	"testing"

	"github.com/tucats/govax/internal/registers"
)

// TestRTLImageNumbers pins RTLImages: the committed images carry these
// numbers in their code (the high word of every key), so an entry may be
// added only at the end, and none may move or go.
func TestRTLImageNumbers(t *testing.T) {
	t.Parallel()

	want := []string{"", "LIBRTL", "LIBRTL2", "MTHRTL", "LBRSHR", "SECURESHR", "SECURESHRP", "HFSRTL", "DECC$SHR", "CMA$TIS_SHR"}

	if len(RTLImages) < len(want) || !slices.Equal(RTLImages[:len(want)], want) {
		t.Errorf("RTLImages = %q; its first %d must stay %q", RTLImages, len(want), want)
	}
}

// TestRTLKey: a key is the image's number and the offset, and splits
// back into them; a library that isn't an image, or an offset too big
// for the low word, has no key.
func TestRTLKey(t *testing.T) {
	t.Parallel()

	key, ok := RTLKey("MTHRTL", 0x0A38)
	if !ok || key != 3<<16|0x0A38 {
		t.Fatalf("RTLKey(MTHRTL, ^XA38) = %#x, %v; want %#x", key, ok, 3<<16|0x0A38)
	}

	if lib, off, ok := SplitRTLKey(key); !ok || lib != "MTHRTL" || off != 0x0A38 {
		t.Errorf("SplitRTLKey(%#x) = %q, %#x, %v", key, lib, off, ok)
	}

	if name := RTLKeyName(key); name != "MTHRTL+^XA38" {
		t.Errorf("RTLKeyName = %q, want MTHRTL+^XA38", name)
	}

	for _, c := range []struct {
		lib    string
		offset uint32
	}{{"FORRTL", 0}, {"", 0}, {"LIBRTL", 0x10000}} {
		if _, ok := RTLKey(c.lib, c.offset); ok {
			t.Errorf("RTLKey(%q, %#x) has a key, want none", c.lib, c.offset)
		}
	}

	for _, k := range []uint32{0x0478, 0xFFFF0000, uint32(len(RTLImages)) << 16} {
		if _, _, ok := SplitRTLKey(k); ok {
			t.Errorf("SplitRTLKey(%#x) names a library, want none", k)
		}
	}
}

// rtlKeyFixture is an Environment whose shim table has a CALL routine
// (code 9001, its first argument plus one) and a JSB routine (code
// 9002, R0 doubled), each bound to a LIBRTL key, and missing routines
// that record the key they were made for.
func rtlKeyFixture(t *testing.T) (env *Environment, callKey, jsbKey uint32, missing *[]uint32) {
	t.Helper()

	env, _ = fixture()
	shims := env.System.Shims()

	shims.Register(9001, "TEST$PLUS_ONE", func(_ *Environment, argv []uint32) (uint32, error) {
		return argv[0] + 1, nil
	})
	shims.RegisterJSB(9002, "TEST$DOUBLE_R0", func(_ *Environment, regs *JSBRegisters) error {
		regs[0] *= 2

		return nil
	})

	callKey, _ = RTLKey("LIBRTL", 0x0100)
	jsbKey, _ = RTLKey("LIBRTL", 0x0108)
	shims.BindKey(callKey, 9001)
	shims.BindKey(jsbKey, 9002)

	missing = &[]uint32{}
	shims.SetMissing(
		func(key uint32) ShimFunc {
			return func(*Environment, []uint32) (uint32, error) {
				*missing = append(*missing, key)

				return 0x55, nil
			}
		},
		func(key uint32) JSBShimFunc {
			return func(_ *Environment, regs *JSBRegisters) error {
				*missing = append(*missing, key)
				regs[0] = 0x66

				return nil
			}
		},
	)

	env.cpu.SetGPR(registers.SP, 0x8000)

	return env, callKey, jsbKey, missing
}

// TestRTLShimByKey: XFC$RTLSHIM's key runs the routine bound to it with
// the caller's argument list, as XFC$SHIM's code does.
func TestRTLShimByKey(t *testing.T) {
	t.Parallel()

	env, callKey, _, missing := rtlKeyFixture(t)
	putArgs(t, env, 0x1000, []uint32{41})

	r0, handled, err := env.RTLShim(callKey)
	if err != nil || !handled || r0 != 42 {
		t.Errorf("RTLShim = %d, %v, %v; want 42, handled", r0, handled, err)
	}

	if len(*missing) != 0 {
		t.Errorf("missing routines ran for %#x", *missing)
	}
}

// TestRTLJSBShimByKey: XFC$RTLJSB's key runs the JSB routine bound to
// it on the registers.
func TestRTLJSBShimByKey(t *testing.T) {
	t.Parallel()

	env, _, jsbKey, _ := rtlKeyFixture(t)
	env.cpu.SetGPR(registers.R0, 21)

	handled, err := env.RTLJSBShim(jsbKey)
	if err != nil || !handled || env.cpu.GPR(registers.R0) != 42 {
		t.Errorf("RTLJSBShim = %v, %v, R0 %d; want handled, R0 42", handled, err, env.cpu.GPR(registers.R0))
	}
}

// TestRTLShimMissing: a key of a library with no routine bound runs the
// missing routine made for that key (NOTIMPL in govax), and so does a
// key bound to a routine of the other kind: a CALL key to a JSB routine,
// a JSB key to a CALL routine. A key of no library isn't handled.
func TestRTLShimMissing(t *testing.T) {
	t.Parallel()

	env, callKey, jsbKey, missing := rtlKeyFixture(t)
	putArgs(t, env, 0x1000, nil)

	spare, _ := RTLKey("LIBRTL2", 0x0030)

	for _, key := range []uint32{spare, jsbKey} {
		r0, handled, err := env.RTLShim(key)
		if err != nil || !handled || r0 != 0x55 {
			t.Errorf("RTLShim(%#x) = %#x, %v, %v; want the missing routine's 0x55", key, r0, handled, err)
		}
	}

	handled, err := env.RTLJSBShim(callKey)
	if err != nil || !handled || env.cpu.GPR(registers.R0) != 0x66 {
		t.Errorf("RTLJSBShim(%#x) = %v, %v, R0 %#x; want the missing JSB routine's 0x66", callKey, handled, err, env.cpu.GPR(registers.R0))
	}

	if want := []uint32{spare, jsbKey, callKey}; !slices.Equal(*missing, want) {
		t.Errorf("missing routines made for %#x, want %#x", *missing, want)
	}

	if _, handled, _ := env.RTLShim(0xFFFF0000); handled {
		t.Error("RTLShim of a key of no library was handled")
	}

	if handled, _ := env.RTLJSBShim(0x0478); handled {
		t.Error("RTLJSBShim of a key of no library was handled")
	}
}
