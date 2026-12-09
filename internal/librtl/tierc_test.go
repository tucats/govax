package librtl

import (
	"testing"

	"github.com/tucats/govax/internal/vaxfloat"
)

// The Tier C routines' cases VMS's probes didn't reach
// (tierc_oracle_test.go holds the rest to VMS 7.1's output).

// TestUIDText: a UID's text and its parse are each other's inverse, in
// either case and with trailing blanks; anything else isn't a UID.
func TestUIDText(t *testing.T) {
	uid := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}

	text := uidText(uid)
	if text != "04030201-0605-0807-090A-0B0C0D0E0F10" {
		t.Fatalf("text %q", text)
	}

	for _, s := range []string{text, "04030201-0605-0807-090a-0b0c0d0e0f10", text + "    "} {
		got, ok := parseUID(s)
		if !ok || string(got) != string(uid) {
			t.Errorf("parse %q: % X, %v", s, got, ok)
		}
	}

	for _, s := range []string{
		"", "not a uid", text[:35], text + "0",
		"0403020-10605-0807-090A-0B0C0D0E0F10", // a hyphen out of place
		"04030201-0605-0807-090A-0B0C0D0E0F1G", // not a digit
		"+4030201-0605-0807-090A-0B0C0D0E0F10", // a sign
	} {
		if _, ok := parseUID(s); ok {
			t.Errorf("parse %q: taken", s)
		}
	}
}

// TestCompareUID: LIB$COMPARE_UID's result is 1 when the first UID is
// the greater, and the numbers in a UID's first eight bytes compare by
// value, their high bytes first.
func TestCompareUID(t *testing.T) {
	env := fixture(t)
	a := newArena(t, env)

	uid := func(b ...byte) uint32 {
		t.Helper()

		addr := a.next
		a.next += 16

		u := make([]byte, 16)
		copy(u, b)

		if err := env.Memory().Store(env.CPU(), addr, u); err != nil {
			t.Fatal(err)
		}

		return addr
	}

	// The first longword's high byte decides before its low byte does.
	lowFirst, highFirst := uid(2, 0, 0, 0), uid(1, 0, 0, 1)

	for _, c := range []struct {
		a, b uint32
		want uint32
	}{
		{lowFirst, lowFirst, 0},
		{lowFirst, highFirst, 0xFFFFFFFF},
		{highFirst, lowFirst, 1},
	} {
		result := a.long(7)
		if r0 := call(t, env, "LIB$COMPARE_UID", c.a, c.b, result); r0 != ssNormal {
			t.Fatalf("status %#x", r0)
		}

		if got := longword(t, env, result); got != c.want {
			t.Errorf("compare %#x, %#x: %#x, want %#x", c.a, c.b, got, c.want)
		}
	}
}

// TestParseNCB: the connect blocks LIB$PARSE_NCB takes and refuses, and
// an item list cut short.
func TestParseNCB(t *testing.T) {
	for _, c := range []struct {
		ncb, node, task string
		ok              bool
	}{
		{`NODE::"TASK=FOO"`, "NODE", "FOO", true},
		{`NODE::"task=FOO"`, "NODE", "FOO", true},
		{`NODE::"0=FOO"`, "NODE", "FOO", true},
		{`NODE"USER PW ACCT"::"TASK=FOO"`, "NODE", "FOO", true},
		{`1.2::"TASK=FOO"`, "1.2", "FOO", true},
		{`NODE::TASK=FOO`, "", "", false},
		{`"TASK=FOO"`, "", "", false},
		{`FOO`, "", "", false},
		{`NODE::"TASK="`, "", "", false},
		{`NODE::"TASK=FOO/1234"`, "", "", false},
		{`NODE::"17="`, "", "", false},
		{`NODE::"FOO="`, "", "", false},
		{`NODE::"TASK=FOO"X`, "", "", false},
		{`NODE"USER::"TASK=FOO"`, "", "", false},
	} {
		node, task, ok := parseNCB(c.ncb)
		if ok != c.ok || node != c.node || task != c.task {
			t.Errorf("%s: %q %q %v", c.ncb, node, task, ok)
		}
	}

	env := fixture(t)
	a := newArena(t, env)

	// 10 bytes hold the node's item (8) but not the task's (7): it is
	// left out, LIB$_STRTRU, and the length is the node item's.
	out, length := a.desc("0123456789"), a.word(0x5555)
	if r0 := call(t, env, "LIB$PARSE_NCB", a.desc(`NODE::"TASK=FOO"`), out, length); r0 != libStrTru {
		t.Errorf("status %#x, want LIB$_STRTRU", r0)
	}

	if n := uint16(longword(t, env, length)); n != 8 {
		t.Errorf("length %d, want 8", n)
	}

	if got := longword(t, env, longword(t, env, out+4)+8); got&0xFFFF != 0x3938 {
		t.Errorf("bytes past the node's item: %#x, want them untouched", got)
	}
}

// TestCvtDFOverflow: D_floating's largest value rounds past
// F_floating's, which LIB$CVTDF returns as SS$_FLTOVF, storing nothing.
func TestCvtDFOverflow(t *testing.T) {
	env := fixture(t)
	a := newArena(t, env)

	in, out := a.long(0), a.long(0x55555555) // each 8 bytes

	bits := vaxfloat.Largest(vaxfloat.D, false)
	if err := env.Memory().StoreQuadword(env.CPU(), in, bits.Lo); err != nil {
		t.Fatal(err)
	}

	if r0 := call(t, env, "LIB$CVTDF", in, out); r0 != ssFltOvf {
		t.Errorf("status %#x, want SS$_FLTOVF", r0)
	}

	if got := longword(t, env, out); got != 0x55555555 {
		t.Errorf("stored %#x", got)
	}
}

// TestVMMallocPHeap: the _P routines' blocks are a heap of their own:
// LIB$VM_FREE doesn't free one, LIB$VM_FREE_P does, and LIB$VM_REALLOC_P
// keeps a block's bytes when it moves it.
func TestVMMallocPHeap(t *testing.T) {
	env := fixture(t)

	p := call(t, env, "LIB$VM_MALLOC_P", 8)
	if p == 0 {
		t.Fatal("no block")
	}

	putLongword(t, env, p, 0x12345678)

	if r0 := call(t, env, "LIB$VM_FREE", p); r0 != 0 {
		t.Errorf("LIB$VM_FREE of a _P block: %d, want 0", r0)
	}

	moved := call(t, env, "LIB$VM_REALLOC_P", p, 4096)
	if moved == 0 || moved == p {
		t.Fatalf("realloc: %#x", moved)
	}

	if got := longword(t, env, moved); got != 0x12345678 {
		t.Errorf("realloc kept %#x", got)
	}

	if r0 := call(t, env, "LIB$VM_FREE_P", moved); r0 != 1 {
		t.Errorf("LIB$VM_FREE_P: %d, want 1", r0)
	}

	if r0 := call(t, env, "LIB$VM_MALLOC_INIT_P"); r0 != mallocPInit {
		t.Errorf("LIB$VM_MALLOC_INIT_P: %#x", r0)
	}
}
