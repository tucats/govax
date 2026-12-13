package machine

import (
	"errors"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/registers"
)

// TestBindRTLKeys: every ShimTable routine of a run-time library image
// that has a shim code is reachable by its key (bindRTLKeys), bound to a
// code of a routine at that same library and offset.
func TestBindRTLKeys(t *testing.T) {
	t.Parallel()

	c := newRunnableMachine(t)
	shims := c.ProcessOne().System.Shims()

	byCode := map[uint32]corevms.ShimLink{}
	for _, e := range ShimTable {
		if e.Code != 0 {
			byCode[e.Code] = e
		}
	}

	bound := 0

	for _, e := range ShimTable {
		key, ok := corevms.RTLKey(e.Library, e.Offset)
		if !ok || e.Code == 0 || e.Data != nil {
			continue
		}

		code, ok := shims.KeyCode(key)
		if !ok {
			t.Errorf("%s (%s+^X%X) has no key bound", e.Name, e.Library, e.Offset)

			continue
		}

		if got := byCode[code]; got.Library != e.Library || got.Offset != e.Offset {
			t.Errorf("%s's key is bound to code %d, %s at %s+^X%X", e.Name, code, got.Name, got.Library, got.Offset)
		}

		bound++
	}

	// LIBRTL alone has hundreds; a handful would mean the loop skipped
	// most of the table.
	if bound < 500 {
		t.Errorf("%d routines bound by key, want every library's (hundreds)", bound)
	}
}

// TestRTLKeyRoutine: a NOTIMPL message names a key's routine by the
// image's symbol at that offset, or else by the image and offset.
func TestRTLKeyRoutine(t *testing.T) {
	t.Parallel()

	key, _ := corevms.RTLKey("LIBRTL", 0x0478)
	if got := rtlKeyRoutine(key); got != "LIB$PUT_OUTPUT" {
		t.Errorf("rtlKeyRoutine(LIBRTL+^X478) = %q, want LIB$PUT_OUTPUT", got)
	}

	spare, _ := corevms.RTLKey("LIBRTL2", 0x0030) // one of LIBRTL2's spare slots
	if got := rtlKeyRoutine(spare); got != "at LIBRTL2+^X30" {
		t.Errorf("rtlKeyRoutine(LIBRTL2+^X30) = %q, want \"at LIBRTL2+^X30\"", got)
	}
}

// TestRTLShimStubRuns: a stub as a run-time library image writes it,
// .ENTRY ^M<>, MOVL #key,R0, XFC #XFC$RTLSHIM, RET, is a callable
// procedure whose key reaches the Go routine: DECC$ISASCII, DECC$SHR's
// entry at ^X28, returns 1.
func TestRTLShimStubRuns(t *testing.T) {
	t.Parallel()

	c := newRunnableMachine(t)
	c.Engine.SetModeStack(registers.Kernel, false)

	page, err := c.ProcessOne().AllocateS0(1, 0, "test stubs")
	if err != nil {
		t.Fatal(err)
	}

	key, _ := corevms.RTLKey("DECC$SHR", 0x0028)
	stub := []byte{
		0x00, 0x00, // entry mask
		0xD0, 0x8F, byte(key), byte(key >> 8), byte(key >> 16), byte(key >> 24), 0x50, // MOVL I^#key,R0
		0xFC, 0x06, // XFC #XFC$RTLSHIM
		0x04, // RET
	}

	if err := c.storeBytes(page, stub); err != nil {
		t.Fatal(err)
	}

	if err := c.Engine.CallEntry(page); err != nil {
		t.Fatalf("CallEntry: %v", err)
	}

	for range 100 {
		err := c.Engine.Step()
		if err == nil {
			continue
		}

		if errors.Is(err, cpu.ErrConsoleCallReturned) {
			break
		}

		t.Fatalf("Step: %v", err)
	}

	if got := c.CPU.GPR(registers.R0); got != 1 {
		t.Errorf("R0 after the DECC$ISASCII stub = %d, want 1", got)
	}
}
