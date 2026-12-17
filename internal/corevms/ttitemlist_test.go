package corevms

import (
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

var fnReadExtend = fnReadVBlk | vmsdef.Symbols["IO$M_EXTEND"]

// trm is a $TRMDEF value by name, for the tests' item lists.
func trm(t *testing.T, name string) uint16 {
	t.Helper()

	v, ok := vmsdef.ProbedDefinitions[name]
	if !ok {
		t.Fatalf("no %s", name)
	}

	return uint16(v)
}

// itemRead makes an item-list read of a size-byte buffer at buf with
// list, and returns $QIO's R0.
func itemRead(t *testing.T, env *Environment, a *arena, ch, iosb, buf, size uint32, list ...item) uint32 {
	t.Helper()

	return callQIO(t, env, qioArgs{efn: 1, channel: ch, function: fnReadExtend, iosb: iosb,
		p: [6]uint32{buf, size, 0, 0, a.items(list...), uint32(12 * len(list))}})
}

// TestItemListRead_modifiers: TRM$_MODIFIERS's CVTLOW, TRM$_PROMPT, and
// TRM$_TERM's long form (the manual's example: Return and $) describe the
// read; the IOSB is a read's, the cursor at the line's end.
func TestItemListRead_modifiers(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)

	mask := a.alloc(8)
	putLongword(t, env, mask, 1<<0x0D)
	putWord(t, env, mask+4, 1<<4)

	wantR0(t, itemRead(t, env, a, ch, iosb, buf, 20,
		item{code: trm(t, "TRM$_MODIFIERS"), buf: vmsdef.ProbedDefinitions["TRM$M_TM_CVTLOW"]},
		item{code: trm(t, "TRM$_PROMPT"), buflen: 2, buf: a.str("? ")},
		item{code: trm(t, "TRM$_TERM"), buflen: 6, buf: mask},
	), ssNormal)

	line.Feed("ab$")
	env.pollEvents()

	if st, n, info := readIOSB(a, iosb); st != ssNormal || n != 2 || info != 0x1FF24 {
		t.Errorf("IOSB = %d, %d, %#x; want SS$_NORMAL, 2, $ of size 1, the status byte all ones", st, n, info)
	}

	if got := a.readString(buf, 3); got != "AB$" {
		t.Errorf("buffer %q, want AB$", got)
	}

	if got := line.TakeOutput(); got != "? AB$" {
		t.Errorf("echo %q, want the prompt, AB, and the $", got)
	}
}

// TestItemListRead_initial: TRM$_INISTRNG starts the line, echoed from
// TRM$_INIOFFSET; the IOSB's last byte is how far the cursor was from the
// line's end.
func TestItemListRead_initial(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)

	wantR0(t, itemRead(t, env, a, ch, iosb, buf, 20,
		item{code: trm(t, "TRM$_PROMPT"), buflen: 2, buf: a.str("> ")},
		item{code: trm(t, "TRM$_INISTRNG"), buflen: 3, buf: a.str("abc")},
		item{code: trm(t, "TRM$_INIOFFSET"), buf: 1},
	), ssNormal)

	if got := line.TakeOutput(); got != "abc" {
		t.Errorf("echo %q, want abc and no prompt", got)
	}

	line.Feed("\x1b[D\x1b[D\r")
	env.pollEvents()

	if st, n, info := readIOSB(a, iosb); st != ssNormal || n != 3 || info != 0x0201FF0D {
		t.Errorf("IOSB = %d, %d, %#x; want SS$_NORMAL, 3, Return with the cursor 2 from the end", st, n, info)
	}

	if got := a.readString(buf, 3); got != "abc" {
		t.Errorf("buffer %q, want abc", got)
	}
}

// TestItemListRead_escapeRoom: TRM$_ESCTRMOVR keeps room for an escape
// sequence that ends the read, which data can't use; without it the
// sequence is cut short.
func TestItemListRead_escapeRoom(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)
	escape := item{code: trm(t, "TRM$_MODIFIERS"), buf: vmsdef.ProbedDefinitions["TRM$M_TM_ESCAPE"]}

	overflow := item{code: trm(t, "TRM$_ESCTRMOVR"), buf: 3}

	line.Feed("a\x1bOP")
	wantR0(t, itemRead(t, env, a, ch, iosb, buf, 5, escape, overflow), ssNormal)

	if st, n, info := readIOSB(a, iosb); st != ssNormal || n != 1 || info != 0x3FF1B {
		t.Errorf("with room: IOSB = %d, %d, %#x; want SS$_NORMAL, 1, ESC of size 3", st, n, info)
	}

	if got := a.readString(buf, 4); got != "a\x1bOP" {
		t.Errorf("buffer %q, want a and PF1", got)
	}

	// The data stops short of the room: ab fills 5 bytes less 3.
	line.Feed("ab")
	wantR0(t, itemRead(t, env, a, ch, iosb, buf, 5, escape, overflow), ssNormal)

	if st, n, info := readIOSB(a, iosb); st != ssNormal || n != 2 || info != 0xFF00 {
		t.Errorf("full: IOSB = %d, %d, %#x; want SS$_NORMAL, 2, no terminator", st, n, info)
	}

	line.Feed("a\x1bOP")
	wantR0(t, itemRead(t, env, a, ch, iosb, buf, 3, escape), ssNormal)

	if st, n, _ := readIOSB(a, iosb); st != uint16(ssPartEscape) || n != 1 {
		t.Errorf("no room: IOSB = %d, %d; want SS$_PARTESCAPE, 1", st, n)
	}
}

// TestItemListRead_timeoutAndRecall: TRM$_TIMEOUT 0 reads the type-ahead
// alone; TRM$M_TM_NORECALL recalls nothing; TRM$M_TM_NOEDIT turns line
// editing off, so an arrow is dropped.
func TestItemListRead_timeoutAndRecall(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)
	modifiers := func(name string) item {
		return item{code: trm(t, "TRM$_MODIFIERS"), buf: vmsdef.ProbedDefinitions[name]}
	}

	line.Feed("ab")
	wantR0(t, itemRead(t, env, a, ch, iosb, buf, 20, item{code: trm(t, "TRM$_TIMEOUT")}), ssNormal)

	if st, n, _ := readIOSB(a, iosb); st != uint16(ssTimeout) || n != 2 {
		t.Errorf("TIMEOUT 0: IOSB = %d, %d; want SS$_TIMEOUT, 2", st, n)
	}

	// The line just read is the one Up recalls, but not with NORECALL:
	// Up is Ctrl/B, a terminator (testdata/get190b's Q08).
	line.Feed("first\r")
	wantR0(t, itemRead(t, env, a, ch, iosb, buf, 20), ssNormal)

	line.Feed("\x1b[A")
	wantR0(t, itemRead(t, env, a, ch, iosb, buf, 20, modifiers("TRM$M_TM_NORECALL")), ssNormal)

	if _, n, info := readIOSB(a, iosb); n != 0 || info&0xFF00FF != 0x10002 {
		t.Errorf("NORECALL: read %q, IOSB %#x, want nothing, Ctrl/B the terminator", a.readString(buf, n), info)
	}

	line.Feed("ab\x1b[Dc\r")
	wantR0(t, itemRead(t, env, a, ch, iosb, buf, 20, modifiers("TRM$M_TM_NOEDIT")), ssNormal)

	if _, n, _ := readIOSB(a, iosb); a.readString(buf, n) != "abc" {
		t.Errorf("NOEDIT: read %q, want abc", a.readString(buf, n))
	}

	line.Feed("ab\x1b[Dc\r")
	wantR0(t, itemRead(t, env, a, ch, iosb, buf, 20), ssNormal)

	// Line editing on, the terminal in overstrike mode: c replaces b.
	if _, n, _ := readIOSB(a, iosb); a.readString(buf, n) != "ac" {
		t.Errorf("editing: read %q, want ac", a.readString(buf, n))
	}
}

// TestItemListRead_badParam: what the read refuses.
func TestItemListRead_badParam(t *testing.T) {
	env, _, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)
	modifiers := trm(t, "TRM$_MODIFIERS")

	cases := []struct {
		name string
		list []item
	}{
		{"an item twice", []item{{code: modifiers}, {code: modifiers}}},
		{"an unknown item", []item{{code: 99}}},
		{"an unknown modifier", []item{{code: modifiers, buf: 1}}},
		{"MODIFIERS with a length", []item{{code: modifiers, buflen: 4}}},
		{"an edit mode that isn't", []item{{code: trm(t, "TRM$_EDITMODE"), buf: 7}}},
		{"ESCTRMOVR past the buffer", []item{{code: trm(t, "TRM$_ESCTRMOVR"), buf: 21}}},
	}

	for _, c := range cases {
		if got := itemRead(t, env, a, ch, iosb, buf, 20, c.list...); got != ssBadParam {
			t.Errorf("%s: R0 %d, want SS$_BADPARAM", c.name, got)
		}
	}

	// A list that isn't whole items, and another modifier with EXTEND.
	if got := callQIO(t, env, qioArgs{efn: 1, channel: ch, function: fnReadExtend, iosb: iosb,
		p: [6]uint32{buf, 20, 0, 0, a.items(item{code: modifiers}), 13}}); got != ssBadParam {
		t.Errorf("13 bytes of list: R0 %d, want SS$_BADPARAM", got)
	}

	if got := callQIO(t, env, qioArgs{efn: 1, channel: ch, function: fnReadExtend | modNoEcho, iosb: iosb,
		p: [6]uint32{buf, 20}}); got != ssBadParam {
		t.Errorf("EXTEND!NOECHO: R0 %d, want SS$_BADPARAM", got)
	}
}

// TestItemListRead_host: at a terminal the host edits, the initial text
// starts the data and the terminator set is the item list's.
func TestItemListRead_host(t *testing.T) {
	env, out, a, ch := qioFixture(t, "cd\n")
	iosb, buf := a.alloc(8), a.alloc(20)

	wantR0(t, itemRead(t, env, a, ch, iosb, buf, 20,
		item{code: trm(t, "TRM$_PROMPT"), buflen: 2, buf: a.str("> ")},
		item{code: trm(t, "TRM$_INISTRNG"), buflen: 2, buf: a.str("ab")},
	), ssNormal)

	if st, n, info := readIOSB(a, iosb); st != ssNormal || n != 4 || info != 0x1FF0D {
		t.Errorf("IOSB = %d, %d, %#x; want SS$_NORMAL, 4, Return", st, n, info)
	}

	if got := a.readString(buf, 4); got != "abcd" {
		t.Errorf("buffer %q, want abcd", got)
	}

	if got := out.String(); got != "> ab" {
		t.Errorf("output %q, want the prompt and the initial text", got)
	}
}

// TestItemListRead_record: RMS's $GET with RAB$V_ETO reads by its
// XABTRM's item list (TerminalItems), by the same rules as an item-list
// $QIO: the prompt, the initial text echoed from its offset, CVTLOW, and
// an escape sequence ending the record in the room ESCTRMOVR keeps.
func TestItemListRead_record(t *testing.T) {
	env, line, a, _ := drivenFixture(t)
	read := recordReader(t, env)

	modifiers := vmsdef.ProbedDefinitions["TRM$M_TM_CVTLOW"] | vmsdef.ProbedDefinitions["TRM$M_TM_ESCAPE"]
	list := a.items(
		item{code: trm(t, "TRM$_MODIFIERS"), buf: modifiers},
		item{code: trm(t, "TRM$_PROMPT"), buflen: 3, buf: a.str("E> ")},
		item{code: trm(t, "TRM$_INISTRNG"), buflen: 2, buf: a.str("xy")},
		item{code: trm(t, "TRM$_INIOFFSET"), buf: 2},
		item{code: trm(t, "TRM$_ESCTRMOVR"), buf: 3},
	)

	asked, status := env.TerminalItems(list, 5*12, 7)
	if status != 0 {
		t.Fatalf("TerminalItems refused the list: %d", status)
	}

	line.Feed("a\x1bOP")

	rec, err := read(asked)
	if err != nil || string(rec.Data) != "xyA" || string(rec.Terminator) != "\x1bOP" || rec.Status != rms.TerminalEnded {
		t.Errorf("the record %+v, %v; want xyA ended by PF1", rec, err)
	}

	if got := line.TakeOutput(); got != "yA" {
		t.Errorf("echoed %q, want y and A, no prompt", got)
	}

	if _, status := env.TerminalItems(a.items(item{code: 99}), 12, 80); status != ssBadParam {
		t.Errorf("an unknown item: %d, want SS$_BADPARAM", status)
	}
}

// verifyItems is the item list of a read-verify read of a DD-MMM-YY
// field (the manual's example's form), the fill a space shown as *, with
// modifiers, typed from its start (INIOFFSET 0).
func verifyItems(t *testing.T, a *arena, modifiers uint32) []item {
	t.Helper()

	n, l := byte(0x04), byte(0x03) // TRM$M_CV_NUMERIC; TRM$M_CV_UPPER!LOWER
	picture := string([]byte{n, n, 0, l, l, l, 0, n, n})

	return []item{
		{code: trm(t, "TRM$_EDITMODE"), buf: vmsdef.ProbedDefinitions["TRM$K_EM_RDVERIFY"]},
		{code: trm(t, "TRM$_MODIFIERS"), buf: modifiers},
		{code: trm(t, "TRM$_PROMPT"), buflen: 3, buf: a.str("D: ")},
		{code: trm(t, "TRM$_INISTRNG"), buflen: 9, buf: a.str("  -   -  ")},
		{code: trm(t, "TRM$_PICSTRNG"), buflen: 9, buf: a.str(picture)},
		{code: trm(t, "TRM$_FILLCHR"), buf: '*' | ' '<<8},
		{code: trm(t, "TRM$_INIOFFSET")},
	}
}

// TestItemListRead_verify: a read-verify read stores the field; AUTO_TAB
// ends it as the field fills, with no terminator, and without ARROWS or
// TOGGLE the status byte all ones and the cursor's byte 0 (VMS 7.1's
// %X0000FF00, testdata/get190b's V01); a character that fails ends it as
// its terminator, its index in the last byte.
func TestItemListRead_verify(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)
	m := vmsdef.ProbedDefinitions

	line.Feed("12jan99")
	wantR0(t, itemRead(t, env, a, ch, iosb, buf, 20, verifyItems(t, a, m["TRM$M_TM_CVTLOW"]|m["TRM$M_TM_AUTO_TAB"])...),
		ssNormal)

	if st, n, info := readIOSB(a, iosb); st != ssNormal || n != 9 || info != 0x0000FF00 {
		t.Errorf("AUTO_TAB: IOSB = %d, %d, %#x; want SS$_NORMAL, 9, %%X0000FF00", st, n, info)
	}

	if got := a.readString(buf, 9); got != "12-JAN-99" {
		t.Errorf("buffer %q, want 12-JAN-99", got)
	}

	if got := line.TakeOutput(); got != "D: 12-JAN-99" {
		t.Errorf("echo %q, want the prompt and the field", got)
	}

	line.Feed("1x")
	wantR0(t, itemRead(t, env, a, ch, iosb, buf, 20, verifyItems(t, a, 0)...), ssNormal)

	if st, n, info := readIOSB(a, iosb); st != ssNormal || n != 9 || info != 0x0101FF78 {
		t.Errorf("x: IOSB = %d, %d, %#x; want SS$_NORMAL, 9, x at 1", st, n, info)
	}

	if got := a.readString(buf, 9); got != "1 -   -  " {
		t.Errorf("buffer %q, want 1 and the rest of the field", got)
	}
}

// TestItemListRead_verifyBadParam: a read-verify read needs its initial
// and picture strings, as long as each other, and fitting the buffer.
func TestItemListRead_verifyBadParam(t *testing.T) {
	env, _, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)

	full := verifyItems(t, a, 0)
	noPicture := append(append([]item{}, full[:4]...), full[5])

	short := append([]item{}, full...)
	short[4].buflen = 8

	for name, list := range map[string][]item{"no picture": noPicture, "a short picture": short} {
		if got := itemRead(t, env, a, ch, iosb, buf, 20, list...); got != ssBadParam {
			t.Errorf("%s: R0 %d, want SS$_BADPARAM", name, got)
		}
	}

	if got := itemRead(t, env, a, ch, iosb, buf, 8, full...); got != ssBadParam {
		t.Errorf("a field past the buffer: R0 %d, want SS$_BADPARAM", got)
	}

	// The modifiers VMS 7.1 refused together (testdata/get190b's V23,
	// V30 to V32, V35, V37).
	m := vmsdef.ProbedDefinitions
	for name, mods := range map[string]uint32{
		"OTHERWAY without TOGGLE": m["TRM$M_TM_OTHERWAY"],
		"TOGGLE without ARROWS":   m["TRM$M_TM_TOGGLE"],
		"R_JUST with TOGGLE":      m["TRM$M_TM_R_JUST"] | m["TRM$M_TM_TOGGLE"] | m["TRM$M_TM_ARROWS"],
		"R_JUST with ARROWS":      m["TRM$M_TM_R_JUST"] | m["TRM$M_TM_ARROWS"],
	} {
		if got := itemRead(t, env, a, ch, iosb, buf, 20, verifyItems(t, a, mods)...); got != ssBadParam {
			t.Errorf("%s: R0 %d, want SS$_BADPARAM", name, got)
		}
	}

	// An INIOFFSET past the initial string (Q28).
	past := append(verifyItems(t, a, 0)[:6], item{code: trm(t, "TRM$_INIOFFSET"), buf: 10})
	if got := itemRead(t, env, a, ch, iosb, buf, 20, past...); got != ssBadParam {
		t.Errorf("INIOFFSET 10 for a field of 9: R0 %d, want SS$_BADPARAM", got)
	}
}

// TestItemListRead_verifyBrokenInto: a write that breaks through ends a
// read-verify read with SS$_OPINCOMPL, the field as it stood.
func TestItemListRead_verifyBrokenInto(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	iosb, buf, writeIOSB := a.alloc(8), a.alloc(20), a.alloc(8)

	wantR0(t, itemRead(t, env, a, ch, iosb, buf, 20, verifyItems(t, a, 0)...), ssNormal)

	line.Feed("1")
	env.pollEvents()

	wantR0(t, callQIO(t, env, qioArgs{efn: 2, channel: ch, function: fnWriteVBlk | modBreakthru, iosb: writeIOSB,
		p: [6]uint32{a.str("\r\nnews\r\n"), 8}}), ssNormal)
	env.pollEvents()

	if st, n, _ := readIOSB(a, iosb); st != uint16(ssOpIncompl) || n != 9 {
		t.Errorf("IOSB = %d, %d; want SS$_OPINCOMPL, 9", st, n)
	}

	if got := a.readString(buf, 9); got != "1 -   -  " {
		t.Errorf("buffer %q, want the field as it stood", got)
	}

	// The read's row is owed its end: the next write starts with CR LF,
	// as VMS 7.1's next record did (testdata/get190b's V16).
	_ = line.TakeOutput()

	wantR0(t, callQIO(t, env, qioArgs{efn: 2, channel: ch, function: fnWriteVBlk, iosb: writeIOSB,
		p: [6]uint32{a.str("next"), 4}}), ssNormal)
	env.pollEvents()

	if got := line.TakeOutput(); got != "\r\nnext" {
		t.Errorf("the next write %q, want CR LF before it", got)
	}
}

// TestItemListRead_verifyHost: at a terminal the host edits, the field's
// rules take the line's characters.
func TestItemListRead_verifyHost(t *testing.T) {
	env, _, a, ch := qioFixture(t, "12jan99\n")
	iosb, buf := a.alloc(8), a.alloc(20)

	wantR0(t, itemRead(t, env, a, ch, iosb, buf, 20,
		verifyItems(t, a, vmsdef.ProbedDefinitions["TRM$M_TM_CVTLOW"])...), ssNormal)

	if st, n, info := readIOSB(a, iosb); st != ssNormal || n != 9 || info&0xFF != 0x0D {
		t.Errorf("IOSB = %d, %d, %#x; want SS$_NORMAL, 9, ended by Return", st, n, info)
	}

	if got := a.readString(buf, 9); got != "12-JAN-99" {
		t.Errorf("buffer %q, want 12-JAN-99", got)
	}
}

// TestItemListRead_verifyRecord: a XABTRM's read-verify list makes RMS's
// $GET a read-verify read; the record is the field.
func TestItemListRead_verifyRecord(t *testing.T) {
	env, line, a, _ := drivenFixture(t)
	read := recordReader(t, env)

	list := verifyItems(t, a, 0)

	asked, status := env.TerminalItems(a.items(list...), uint32(12*len(list)), 80)
	if status != 0 || asked.Verify == nil {
		t.Fatalf("TerminalItems: %d, %+v; want a read-verify read", status, asked)
	}

	line.Feed("31DEC\r")

	rec, err := read(asked)
	if err != nil || string(rec.Data) != "31-DEC-  " || string(rec.Terminator) != "\r" || rec.Status != rms.TerminalEnded {
		t.Errorf("the record %+v, %v; want the field, Return its terminator", rec, err)
	}
}
