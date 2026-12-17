package ttline

import "slices"

// Read-verify mode (TRM$K_EM_RDVERIFY: the I/O User's Reference Manual,
// 5.3.1.4): the read is a form's field. The initial string is the field
// as it starts, the picture string says what each of its positions takes
// (a mask of character classes, or 0 for a marker, a position the user
// can't type in, shown as the initial string has it), and each key is
// checked against the position it would fill: a character that passes is
// stored and echoed and the cursor moves on, over markers; one that
// doesn't, or a control character, isn't echoed and ends the read as its
// terminator. Read verification sets the terminator set aside; line
// editing is the delete key alone.
//
// The fill character in the initial string marks an empty position,
// shown on the screen as the clear character (TRM$_FILLCHR's two bytes).
//
// A left-justified field (the default) is typed into from the position
// TRM$_INIOFFSET names (Params.EchoFrom; the driver makes it the whole
// field when the list has none): after the prompt the initial string up
// to there is shown, and the markers after it, the cursor left at the
// next data position. VMS 7.1 started an offset of 0 at the field's
// start, and an offset of 9 in a field of 9, or none, at its end, where
// the first character typed was the terminator (testdata/get190b's V01,
// V05, V20). A field is full once its last data position is typed in; the
// next character ends the read, the terminator, its index one past the
// field's end. A right-justified field (TRM$M_TM_R_JUST) is typed into at
// its right end, the characters before shifting left, the prompt and the
// whole field written again after each key; it is full once a character
// other than the fill reaches its first data position. With
// TRM$M_TM_AUTO_TAB a field that fills ends the read at once, with no
// terminator (Reason Full, Result.FieldFull); without it a character
// typed into a full field ends the read as its terminator, FieldFull
// clear whether the cursor started at the field's end (V10) or came there
// by typing or Right (V36): only AUTO_TAB sets it.
//
// DELETE takes back the last character typed (left-justified: the
// position before the cursor, the fill put back; right-justified: the
// field shifted right). TRM$M_TM_TERM_DEL ends the read when DELETE is
// typed at the field's start. TRM$M_TM_ARROWS lets Left and Right move
// in a left-justified field, and TRM$M_TM_TERM_ARROW ends the read when
// one would move past its end; the keys' sequences are read only when the
// read takes escape sequences (Params.Escape, TRM$M_TM_ESCAPE): without
// it ESC is a character like any other, which no class takes, and it ends
// the read alone, the rest of the sequence left typed ahead (V07, V08).
// TRM$M_TM_TOGGLE makes Ctrl/A switch between overstrike and insert; a
// left-justified field starts in overstrike, a right-justified one in
// insert, each the other way with TRM$M_TM_OTHERWAY. TRM$_ALTECHSTR is
// written once, as the first character typed is taken, before its echo
// (V15: "!!12-"). TRM$M_TM_NOCLEAR shows a fill after any other
// character of the field, a marker's too, as itself, not the clear
// character (V14 showed "**-   -  " for "  -   -  ").
//
// What the manual leaves open is decided here and unconfirmed: the
// classes (below); a fill typed is a character like any other; an escape
// sequence that isn't an arrow the read takes ends it as its terminator;
// a right-justified field's overstrike replaces its last position;
// DELETE at a field's start without TERM_DEL does nothing.

// The character classes of a picture string's byte: $TRMDEF's
// TRM$M_CV_ values, which VMS 7.1 printed (testdata/get190's S01).
const (
	CVUpper     = 0x01 // A-Z
	CVLower     = 0x02 // a-z
	CVNumeric   = 0x04 // 0-9
	CVNumPunc   = 0x08 // + - .
	CVPrintable = 0x10 // a printing ASCII character, space to ~
	CVAny       = 0x20 // any character but a control character
)

// Verify is a read-verify read's field: Params.Initial is its initial
// string, Params.EchoFrom how much of it is shown after the prompt.
type Verify struct {
	// Picture is a mask of CV classes per position of the field, 0 for
	// a marker; as long as the initial string.
	Picture []byte

	// Fill is the character that marks an empty position in the initial
	// string; Clear is what the screen shows for it.
	Fill, Clear byte

	// The modifiers: TRM$M_TM_R_JUST, AUTO_TAB, ARROWS, TERM_ARROW,
	// TERM_DEL, TOGGLE, OTHERWAY, NOCLEAR.
	RightJustify, AutoTab, Arrows, TermArrow, TermDel, Toggle, OtherWay, NoClear bool

	// AltEcho is written before the first character typed is echoed.
	AltEcho []byte
}

// verifyState is a read-verify read in progress.
type verifyState struct {
	v Verify

	// field is the field as it is now; data the indexes of its data
	// positions, in order.
	field []byte
	data  []int

	// k is the index in data of the position the cursor is at (len(data)
	// when the field is full); pos is the cursor's index in field.
	k, pos int

	// insert is insert mode; typed says a character has been taken
	// (ALTECHSTR); overflow that a character the field would take, typed
	// into a full right-justified field, ended the read.
	insert, typed, overflow bool
}

// valid reports whether c may be typed where the picture's mask is. ANY
// takes Tab (VMS 7.1 stored "~\t" in two ANY positions: testdata/get190b's
// V21); the other control characters, and DEL, no class takes
// (unconfirmed for ANY but Return, V04's terminator in a digit's place).
func valid(mask, c byte) bool {
	switch {
	case c == keyTab && mask&CVAny != 0:
		return true
	case c < 0x20 || c == keyDEL:
		return false
	case mask&CVAny != 0:
		return true
	case mask&CVPrintable != 0 && c < 0x7F:
		return true
	case mask&CVUpper != 0 && c >= 'A' && c <= 'Z':
		return true
	case mask&CVLower != 0 && c >= 'a' && c <= 'z':
		return true
	case mask&CVNumeric != 0 && c >= '0' && c <= '9':
		return true
	case mask&CVNumPunc != 0 && (c == '+' || c == '-' || c == '.'):
		return true
	}

	return false
}

// startVerify begins a read-verify read: the prompt is in the echo
// already.
func (e *Editor) startVerify() {
	v := e.p.Verify
	s := &verifyState{v: *v, field: []byte(e.p.Initial)}

	for i, m := range v.Picture {
		if i < len(s.field) && m != 0 {
			s.data = append(s.data, i)
		}
	}

	e.v = s

	if v.RightJustify {
		s.insert = !v.OtherWay
		s.pos = len(s.field)
		e.write(e.showField(0, min(max(e.p.EchoFrom, 0), len(s.field))))

		return
	}

	s.insert = v.OtherWay

	// The field up to EchoFrom, and the markers after it, then the
	// cursor at the next data position (past the field when there is
	// none).
	from := min(max(e.p.EchoFrom, 0), len(s.field))
	for s.k < len(s.data) && s.data[s.k] < from {
		s.k++
	}

	s.pos = e.nextPos()
	e.write(e.showField(0, s.pos))
}

// show is the screen's character for the field's position i: the clear
// character for the fill, but, with NOCLEAR, for a fill after a typed
// character.
func (e *Editor) show(i int) byte {
	s := e.v
	c := s.field[i]

	if c != s.v.Fill {
		return c
	}

	if s.v.NoClear && slices.ContainsFunc(s.field[:i], func(f byte) bool { return f != s.v.Fill }) {
		return c
	}

	return s.v.Clear
}

// showField is the screen's characters for field[from:to].
func (e *Editor) showField(from, to int) string {
	out := make([]byte, 0, max(to-from, 0))
	for i := from; i < to; i++ {
		out = append(out, e.show(i))
	}

	return string(out)
}

// verifyKey takes one key of a read-verify read.
func (e *Editor) verifyKey(b byte) {
	s := e.v

	if e.esc.active() {
		switch e.esc.add(b) {
		case escMore:
		case escComplete, escBad:
			seq := slices.Clone(e.esc.seq)
			e.esc.reset()
			e.verifySequence(seq)
		}

		return
	}

	switch {
	case (b == keyEscape || b == keyCSI || b == keySS3) && e.p.Escape:
		e.esc.start(b)

		return
	case b == keyDEL:
		e.verifyDelete()

		return
	case b == keyCtrlA && s.v.Toggle:
		s.insert = !s.insert

		return
	}

	// CVTLOW upcases what is stored and echoed; a character that ends
	// the read is its terminator as typed.
	c := b
	if e.p.Upcase && c >= 'a' && c <= 'z' {
		c -= 'a' - 'A'
	}

	if s.v.RightJustify {
		e.rightKey(b, c)
	} else {
		e.leftKey(b, c)
	}
}

// leftKey is a character typed in a left-justified field: b as typed, c
// as stored.
func (e *Editor) leftKey(b, c byte) {
	s := e.v

	// Return at an ANY position is neither data nor the terminator: it
	// is echoed as CR LF and sends the cursor back to the field's first
	// position, what is typed next written over what was there. VMS 7.1
	// stored "bc" for a, Return, b, c in two ANY positions, and never
	// ended a read typed Return, X, Return, X, Return (testdata/get190b's
	// V48, V43, V46); in a full field Return ended the read (V47).
	// Unconfirmed: whether the field's characters are kept or cleared
	// (nothing typed showed them), and a right-justified field's.
	// The field's echo goes on from the new row's first column (V43's X).
	if b == keyCR && s.k < len(s.data) && e.p.Verify.Picture[s.data[s.k]]&CVAny != 0 {
		e.write("\r\n")
		e.startCol = 0
		s.k = 0
		s.pos = e.nextPos()

		return
	}

	if s.k >= len(s.data) || !valid(e.p.Verify.Picture[s.data[s.k]], c) {
		e.verifyFinish([]byte{b}, false)

		return
	}

	p := s.data[s.k]
	e.altEcho()

	if s.insert {
		// The rest of the field shifts right, and the cursor stays on the
		// character inserted: VMS 7.1 wrote "Xb." and three backspaces for
		// X inserted before b, its IOSB's index 1 (testdata/get190b's V28).
		// Decided here, unconfirmed: the next character goes in before it.
		for i := len(s.data) - 1; i > s.k; i-- {
			s.field[s.data[i]] = s.field[s.data[i-1]]
		}

		s.field[p] = c
		e.write(e.showField(p, len(s.field)))
		e.write(lefts(len(s.field) - p))
	} else {
		s.field[p] = c
		e.write(string(e.show(p)))
		s.k++
		s.pos = e.nextPos()
		e.write(e.showField(p+1, s.pos))
	}

	e.afterTyped()
}

// nextPos is the cursor's index for data position k: past the field
// when it is full.
func (e *Editor) nextPos() int {
	if s := e.v; s.k < len(s.data) {
		return s.data[s.k]
	}

	return len(e.v.field)
}

// rightKey is a character typed in a right-justified field: b as
// typed, c as stored.
func (e *Editor) rightKey(b, c byte) {
	s := e.v

	if len(s.data) == 0 || e.fieldFull() || !valid(e.p.Verify.Picture[s.data[len(s.data)-1]], c) {
		s.overflow = len(s.data) > 0 && e.fieldFull() && valid(e.p.Verify.Picture[s.data[len(s.data)-1]], c)
		e.verifyFinish([]byte{b}, false)

		return
	}

	last := len(s.data) - 1
	e.altEcho()

	if s.insert {
		for i := 0; i < last; i++ {
			s.field[s.data[i]] = s.field[s.data[i+1]]
		}
	}

	s.field[s.data[last]] = c
	e.write(string(e.p.Prompt) + e.showField(0, len(s.field)))
	e.afterTyped()
}

// fieldFull reports whether a right-justified field is full: its first
// data position holds a character other than the fill.
func (e *Editor) fieldFull() bool {
	s := e.v

	return len(s.data) > 0 && s.field[s.data[0]] != s.v.Fill
}

// altEcho writes the alternate echo string as the first character typed
// is taken.
func (e *Editor) altEcho() {
	if s := e.v; !s.typed {
		s.typed = true
		e.write(string(s.v.AltEcho))
	}
}

// full reports whether the field is full: a left-justified one's last
// data position typed in, a right-justified one's first.
func (e *Editor) full() bool {
	if e.v.v.RightJustify {
		return e.fieldFull()
	}

	return e.v.k >= len(e.v.data)
}

// afterTyped ends an AUTO_TAB field that is full.
func (e *Editor) afterTyped() {
	if e.full() && e.v.v.AutoTab {
		e.verifyFinish(nil, true)
	}
}

// verifyDelete is DELETE in a read-verify read.
func (e *Editor) verifyDelete() {
	s := e.v

	if s.v.RightJustify {
		empty := true
		for _, i := range s.data {
			empty = empty && s.field[i] == s.v.Fill
		}

		if empty {
			if s.v.TermDel {
				e.verifyFinish([]byte{keyDEL}, false)
			}

			return
		}

		for i := len(s.data) - 1; i > 0; i-- {
			s.field[s.data[i]] = s.field[s.data[i-1]]
		}

		s.field[s.data[0]] = s.v.Fill
		e.write(string(e.p.Prompt) + e.showField(0, len(s.field)))

		return
	}

	if s.k == 0 {
		if s.v.TermDel {
			e.verifyFinish([]byte{keyDEL}, false)
		}

		return
	}

	s.k--
	p := s.data[s.k]
	e.write(lefts(s.pos - p))

	if s.insert {
		for i := s.k; i < len(s.data)-1; i++ {
			s.field[s.data[i]] = s.field[s.data[i+1]]
		}

		s.field[s.data[len(s.data)-1]] = s.v.Fill
		e.write(e.showField(p, len(s.field)))
		e.write(lefts(len(s.field) - p))
	} else {
		s.field[p] = s.v.Fill
		e.write(string(e.show(p)) + lefts(1))
	}

	s.pos = p
}

// verifySequence is an escape sequence in a read-verify read: Left and
// Right with ARROWS in a left-justified field; any other ends the read as
// its terminator.
func (e *Editor) verifySequence(seq []byte) {
	s := e.v
	body, known := body(seq)

	if !known || !s.v.Arrows || s.v.RightJustify || (body != seqLeft && body != seqRight) {
		e.verifyFinish(seq, false)

		return
	}

	if body == seqLeft {
		if s.k == 0 {
			if s.v.TermArrow {
				e.verifyFinish(seq, false)
			}

			return
		}

		s.k--
		p := s.data[s.k]
		e.write(lefts(s.pos - p))
		s.pos = p

		return
	}

	// Right goes on past the last data position, to the field's end, and
	// only there does TERM_ARROW end the read: VMS 7.1 moved over the last
	// position, then took X as the terminator at 9, TRM$V_ST_FIELD_FULL
	// clear (testdata/get190b's V36: only AUTO_TAB sets it).
	if s.k >= len(s.data) {
		if s.v.TermArrow {
			e.verifyFinish(seq, false)
		}

		return
	}

	s.k++
	p := e.nextPos()
	e.write(e.showField(s.pos, p))
	s.pos = p
}

// verifyFinish ends a read-verify read with terminator (nil when an
// AUTO_TAB field filled).
func (e *Editor) verifyFinish(terminator []byte, full bool) {
	s := e.v

	// The cursor's index: zero-based in a left-justified field. A
	// right-justified one is typed into at its last position, so the
	// index is that position's, past it only when a character typed
	// into the full field ended the read: VMS 7.1 gave 2 for "", "  1",
	// " 13", and "123" and Return in a field of three, and 3 for "123"
	// and 4 (testdata/get190b's V38, V34, V11, V41, V12), where the
	// manual's 5.3.1.4 says only "one-based".
	index := s.pos
	if s.v.RightJustify {
		index = max(len(s.data)-1, 0)
		if s.overflow {
			index = len(s.data)
		}
	}

	reason := Terminated
	if full {
		reason = Full
	}

	// The mode the read ended in, if it is the other way from the
	// field's start: insert in a left-justified field, overstrike in a
	// right-justified one.
	otherWay := s.insert != s.v.RightJustify

	e.done = true
	e.result = Result{Line: slices.Clone(s.field), Terminator: terminator, Reason: reason, Cursor: index,
		Verify: true, FieldFull: full, OtherWay: otherWay}
}
