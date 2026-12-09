package librtl

import (
	"testing"

	"github.com/tucats/govax/internal/lnm"
)

// TestLibGetLogical: LIB$GET_LOGICAL translates one level as $TRNLNM does
// (LNM$FILE_DEV by default), writing the equivalence string at index, its
// length, and the highest index; a string cut to fit is LIB$_STRTRU; a
// name it can't find is SS$_NOLOGNAM unless flags asks for no regard to
// case; an access mode ignores outer names; and the argument checks.
func TestLibGetLogical(t *testing.T) {
	env := fixture(t)
	a := newArena(t, env)

	define := func(table, name string, mode lnm.Mode, values ...string) {
		t.Helper()

		eqv := make([]lnm.Equivalence, len(values))
		for i, v := range values {
			eqv[i].Value = v
		}

		if _, err := env.Logicals.Define(table, name, mode, 0, eqv); err != nil {
			t.Fatal(err)
		}
	}

	define(lnm.ProcessTableName, "GL_LIST", lnm.User, "FIRST", "SECOND_ONE")
	define(lnm.ProcessTableName, "GL_MODE", lnm.User, "USER")
	define(lnm.ProcessTableName, "GL_MODE", lnm.Executive, "EXEC")

	// read returns the string at the fixed 20-byte buffer whose
	// descriptor is desc, cut to length n.
	read := func(desc uint32, n uint16) string {
		t.Helper()

		buf := longword(t, env, desc+4)
		b := make([]byte, n)

		for i := range b {
			v, err := env.Memory().LoadByte(env.CPU(), buf+uint32(i))
			if err != nil {
				t.Fatal(err)
			}

			b[i] = v
		}

		return string(b)
	}

	word := func(addr uint32) uint16 { return uint16(longword(t, env, addr)) }

	// The second string of a search list, in a buffer that holds it.
	out, length, maxIndex := a.desc("12345678901234567890"), a.word(0), a.long(7)

	if r0 := call(t, env, "LIB$GET_LOGICAL", a.desc("GL_LIST"), out, length, 0, maxIndex, a.long(1)); r0 != ssNormal {
		t.Fatalf("index 1: status %#x", r0)
	}

	if n := word(length); n != 10 || read(out, n) != "SECOND_ONE" {
		t.Errorf("index 1: %q, length %d", read(out, n), n)
	}

	if m := longword(t, env, maxIndex); m != 1 {
		t.Errorf("max-index %d, want 1", m)
	}

	// Cut to a buffer too short: LIB$_STRTRU, the length the part stored.
	short := a.desc("123")
	if r0 := call(t, env, "LIB$GET_LOGICAL", a.desc("GL_LIST"), short, length, 0, 0, a.long(1)); r0 != libStrTru {
		t.Errorf("short buffer: status %#x, want LIB$_STRTRU", r0)
	}

	if n := word(length); n != 3 || read(short, n) != "SEC" {
		t.Errorf("short buffer: %q, length %d", read(short, n), n)
	}

	// Past the last string: empty, as $TRNLNM's is; 128 is SS$_BADPARAM.
	if r0 := call(t, env, "LIB$GET_LOGICAL", a.desc("GL_LIST"), out, length, 0, 0, a.long(5)); r0 != ssNormal || word(length) != 0 {
		t.Errorf("index 5: status %#x, length %d", r0, word(length))
	}

	if r0 := call(t, env, "LIB$GET_LOGICAL", a.desc("GL_LIST"), out, length, 0, 0, a.long(128)); r0 != ssBadParamTest {
		t.Errorf("index 128: status %#x, want SS$_BADPARAM", r0)
	}

	// Without acmode the outermost mode wins; with executive mode, the
	// user-mode name is ignored.
	if r0 := call(t, env, "LIB$GET_LOGICAL", a.desc("GL_MODE"), out, length); r0 != ssNormal || read(out, word(length)) != "USER" {
		t.Errorf("no acmode: status %#x, %q", r0, read(out, word(length)))
	}

	if r0 := call(t, env, "LIB$GET_LOGICAL", a.desc("GL_MODE"), out, length, 0, 0, 0, a.long(1)); r0 != ssNormal || read(out, word(length)) != "EXEC" {
		t.Errorf("executive mode: status %#x, %q", r0, read(out, word(length)))
	}

	// A table named; case blindness by flags.
	if r0 := call(t, env, "LIB$GET_LOGICAL", a.desc("GL_LIST"), out, length, a.desc("LNM$PROCESS")); r0 != ssNormal || read(out, word(length)) != "FIRST" {
		t.Errorf("LNM$PROCESS: status %#x, %q", r0, read(out, word(length)))
	}

	if r0 := call(t, env, "LIB$GET_LOGICAL", a.desc("gl_list"), out, length); r0 != ssNoLogNamTest {
		t.Errorf("lowercase: status %#x, want SS$_NOLOGNAM", r0)
	}

	if r0 := call(t, env, "LIB$GET_LOGICAL", a.desc("gl_list"), out, length, 0, 0, 0, 0, a.long(1)); r0 != ssNormal || read(out, word(length)) != "FIRST" {
		t.Errorf("case blind: status %#x, %q", r0, read(out, word(length)))
	}

	// The checks.
	for _, c := range []struct {
		what string
		argv []uint32
		want uint32
	}{
		{"no arguments", nil, libWroNumArg},
		{"nine arguments", make([]uint32, 9), libWroNumArg},
		{"no name", []uint32{0, out}, libInvArg},
		{"an empty name", []uint32{a.desc(""), out}, ssIvLogNamTest},
	} {
		if r0 := call(t, env, "LIB$GET_LOGICAL", c.argv...); r0 != c.want {
			t.Errorf("%s: status %#x, want %#x", c.what, r0, c.want)
		}
	}
}
