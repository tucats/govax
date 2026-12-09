package librtl

import "testing"

// TestGetHostname: LIB$GET_HOSTNAME gives the System's host name, flags 0
// or 1 alike (docs/planning/PHASE-159 - WHAT utility.md, question 2), and
// with none answers as VMS 7.1 did with no TCP/IP stack (Phase 158's
// V.15): LIB$_NOHOSNAM, but an empty name for the parsable form.
func TestGetHostname(t *testing.T) {
	env := fixture(t)
	a := newArena(t, env)

	out := a.desc("................")
	length := a.word(0x5555)

	result := func() (string, uint16) {
		t.Helper()

		s, err := readString(env, out)
		if err != nil {
			t.Fatal(err)
		}

		n, err := env.Memory().LoadWord(env.CPU(), length)
		if err != nil {
			t.Fatal(err)
		}

		return s[:n], n
	}

	env.HostName = "BabyGrand"

	for _, flags := range []uint32{0, 1} {
		if got := call(t, env, "LIB$GET_HOSTNAME", out, length, flags); got != ssNormal {
			t.Errorf("flags %d: %#x, want SS$_NORMAL", flags, got)
		}

		if s, n := result(); s != "BabyGrand" || n != 9 {
			t.Errorf("flags %d: %q (%d)", flags, s, n)
		}
	}

	if got := call(t, env, "LIB$GET_HOSTNAME", out, length, 2); got != libInvArg {
		t.Errorf("flags 2: %#x, want LIB$_INVARG", got)
	}

	env.HostName = ""

	if got := call(t, env, "LIB$GET_HOSTNAME", out, length, 0); got != libNoHosNam {
		t.Errorf("no host name: %#x, want LIB$_NOHOSNAM", got)
	}

	if got := call(t, env, "LIB$GET_HOSTNAME", out, length, 1); got != ssNormal {
		t.Errorf("no host name, flags 1: %#x, want SS$_NORMAL", got)
	}

	if s, n := result(); s != "" || n != 0 {
		t.Errorf("no host name, flags 1: %q (%d)", s, n)
	}
}
