package corevms

import (
	"bytes"
	"testing"
)

// TestServiceSysCreateUID: $CREATE_UID writes a 16-byte UID, a new one
// each call, marked as RFC 4122's version 4; an octaword it can't write
// is SS$_ACCVIO.
func TestServiceSysCreateUID(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)

	first, second := a.alloc(uidLength), a.alloc(uidLength)

	wantR0(t, callLNM(t, env, serviceSysCreateUID, first), ssNormal)
	wantR0(t, callLNM(t, env, serviceSysCreateUID, second), ssNormal)

	load := func(addr uint32) []byte {
		t.Helper()

		b := make([]byte, uidLength)
		if err := env.mem.Load(env.cpu, addr, b); err != nil {
			t.Fatal(err)
		}

		return b
	}

	u1, u2 := load(first), load(second)
	if bytes.Equal(u1, u2) {
		t.Errorf("two calls made the same UID % X", u1)
	}

	if u1[6]>>4 != 4 || u1[8]>>6 != 2 {
		t.Errorf("UID % X: version %d, variant bits %b", u1, u1[6]>>4, u1[8]>>6)
	}

	wantR0(t, callLNM(t, env, serviceSysCreateUID), ssAccVio)
	wantR0(t, callLNM(t, env, serviceSysCreateUID, 0x7FFFFFF0), ssAccVio)
}
