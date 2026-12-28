package corevms

import (
	"testing"
)

func putRequest(t *testing.T, env *Environment, addr uint32, request, subrequest byte, length, ptr uint32) {
	t.Helper()

	if err := env.mem.StoreByte(env.cpu, addr, request); err != nil {
		t.Fatal(err)
	}

	if err := env.mem.StoreByte(env.cpu, addr+1, subrequest); err != nil {
		t.Fatal(err)
	}

	putLongword(t, env, addr+4, length)
	putLongword(t, env, addr+8, ptr)
}

func TestServiceSysCliGetSymbol(t *testing.T) {
	env, _ := fixture()
	reqAddr, symAddr := uint32(0x1000), uint32(0x1100)
	putString(t, env, symAddr, "FOO")
	putRequest(t, env, reqAddr, 0x05, 0x13, 3, symAddr) // reqword 0x1305

	r0, err := serviceSysCli(env, []uint32{reqAddr})
	if err != nil {
		t.Fatal(err)
	}

	if r0 != cliUndefinedSymbol {
		t.Errorf("r0 = %#x, want CLI$_UNDSYM (%#x)", r0, cliUndefinedSymbol)
	}
}

// TestServiceSysCliUnknownRequest: a request the service doesn't carry
// out is answered CLI$_INVREQTYP, and nothing stops (the program chose
// the request's bytes).
func TestServiceSysCliUnknownRequest(t *testing.T) {
	env, _ := fixture()
	reqAddr := uint32(0x1000)

	for _, req := range [][2]byte{{0x05, 0x01}, {99, 99}, {0, 0}} {
		putRequest(t, env, reqAddr, req[0], req[1], 0, 0)

		r0, err := serviceSysCli(env, []uint32{reqAddr})
		if err != nil {
			t.Errorf("request %v: err = %v, want none", req, err)
		}

		if r0 != 0x38822 {
			t.Errorf("request %v: r0 = %#x, want CLI$_INVREQTYP (0x38822)", req, r0)
		}
	}
}

func TestRegisterCLIService(t *testing.T) {
	env, _ := fixture()
	if _, ok := env.services.Lookup("SYS$CLI"); !ok {
		t.Error("SYS$CLI not registered")
	}
}
