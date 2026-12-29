package ttline

import (
	"bytes"
	"slices"
)

// Params are a read's parameters: what the program asked for and what
// the terminal's characteristics say, gathered by the caller.
type Params struct {
	// Prompt is the read's prompt, as it goes to the screen (formatted by
	// the caller, as any write is). New's first echo is it; Ctrl/R shows
	// it again.
	Prompt []byte

	// Column is the screen column where the prompt starts (0 at the left
	// margin).
	Column int

	// MaxLen is the most bytes the program's buffer takes: the line ends,
	// with no terminator, when it holds that many. 0 is no limit.
	MaxLen int

	// Terminators is the read's own terminator set (a $QIO's p4), or nil
	// for the default set (DefaultSet).
	Terminators *Set

	// NoEcho echoes nothing typed (IO$M_NOECHO, SET TERMINAL/NOECHO); it
	// also turns line editing off. TrmNoEcho echoes the line but not its
	// terminator (IO$M_TRMNOECHO).
	NoEcho    bool
	TrmNoEcho bool

	// Editing is line editing (SET TERMINAL/LINE_EDITING, TT2$M_EDITING).
	// Insert is the line's starting mode, insert rather than overstrike
	// (SET TERMINAL/INSERT); Ctrl/A switches it for the line.
	Editing bool
	Insert  bool

	// NoFilter makes DEL, Ctrl/U, and Ctrl/R data (IO$M_NOFILTR); it also
	// turns line editing off.
	NoFilter bool

	// PassAll makes every key but a terminator data, with no editing and
	// no escape sequences (SET TERMINAL/PASTHRU, IO$_TTYREADALL).
	PassAll bool

	// Escape makes an escape sequence end the line (IO$M_ESCAPE,
	// TT$M_ESCAPE). Without it, one that is not an editing key is
	// dropped, with line editing on or off, but in a CLI's read
	// (CLIRecall), which it ends unless DropSequences.
	Escape bool

	// DropSequences drops an escape sequence that is not an editing key,
	// with line editing on, instead of ending the line with it: for a
	// caller that hands on cooked lines, which can't end in one (the
	// Windows console's programs' reads). Escape overrides it.
	DropSequences bool

	// Upcase stores and echoes lowercase letters as uppercase
	// (IO$M_CVTLOW, SET TERMINAL/NOLOWERCASE).
	Upcase bool

	// Width is the terminal's width in columns; with Wrap, a line that
	// reaches it continues on the next row (SET TERMINAL/WIDTH, /WRAP).
	Width int
	Wrap  bool

	// MechTab echoes a tab as a tab, not as spaces (TT$M_MECHTAB).
	MechTab bool

	// Recall is the lines that Ctrl/B and the arrows recall, the oldest
	// first; nil for none. CLIRecall says they are a CLI's recall buffer
	// (DCL's), not the driver's own last line: VMS shows the two
	// differently (recallLine).
	Recall    []string
	CLIRecall bool

	// NoRecall turns recall off (TRM$M_TM_NORECALL): Ctrl/B is no
	// editing key, and Up is Ctrl/B; it ends the line if the terminator
	// set has it, as VMS 7.1's driver ended an item-list read at Up with
	// the terminator Ctrl/B (testdata/get190b's Q08).
	NoRecall bool

	// ANSI is a terminal that takes ANSI controls (TT2$M_ANSICRT or
	// TT2$M_DECCRT): Ctrl/Z's Exit is shown in reverse video (Notice).
	ANSI bool

	// Initial is text the line starts with, the cursor after it: a
	// command that DCL's RECALL put back (cut to leave room for a key),
	// or, with Preloaded, an item-list read's TRM$_INISTRNG.
	//
	// A TRM$_INISTRNG is the line whole, and one that fills MaxLen ends
	// the read at once, Full (VMS 7.1: testdata/get190b's Q25). EchoFrom
	// is its TRM$_INIOFFSET, one-based: 0 echoes the prompt and the whole
	// text; n echoes the text from its nth character, and no prompt, the
	// prompt and what comes before taken to be on the screen already
	// (VMS 7.1 echoed "abc", "bc", and "c" for "abc" and 1, 2, and 3:
	// get190b's Q02, Q23, Q24). In a read-verify read EchoFrom is instead
	// the field's position where typing starts (verify.go).
	Initial   string
	EchoFrom  int
	Preloaded bool

	// Verify makes the read a read-verify read (verify.go): Initial is
	// the field, and the terminators and line editing are set aside.
	Verify *Verify

	// EscapeRoom is how many bytes past MaxLen an escape sequence that
	// ends the line may use (an item-list read's TRM$_ESCTRMOVR): the
	// data takes MaxLen, the terminator the room left in both.
	EscapeRoom int

	// Key is a read of one key, a screen editor's (EDT's): the first
	// key typed ends it, whatever the terminators and MaxLen. A
	// character (a UTF-8 character whole) ends it Full, as the line's
	// one character; a control character, DEL among them, is its
	// terminator; an escape sequence is its terminator whole, or ends it
	// BadEscape. Nothing is filtered or edited, and Key echoes nothing
	// itself: the caller asks for NoEcho as well.
	Key bool
}

// Reason is why a line ended.
type Reason int

const (
	// Terminated: a terminator ended it (Result.Terminator).
	Terminated Reason = iota

	// Full: it reached Params.MaxLen, with no terminator.
	Full

	// BadEscape: an escape sequence with bad syntax ended it, in a read
	// that takes escape sequences (SS$_BADESCAPE).
	BadEscape

	// PartEscape: the escape sequence that ended it didn't fit in the
	// program's buffer; Result.Terminator is the part that did
	// (SS$_PARTESCAPE).
	PartEscape

	// Interrupt: F6 was typed, which is Ctrl/C. The caller acts on it as
	// the key it stands for.
	Interrupt
)

// Result is a finished line.
type Result struct {
	// Line is the text typed, without its terminator.
	Line []byte

	// Terminator is what ended the line: a character (Return, Ctrl/Z, or
	// one of the read's own terminators) or a whole escape sequence. Nil
	// for a line that ended full.
	Terminator []byte

	// Reason is why it ended.
	Reason Reason

	// Cursor is the cursor's index in Line when the line ended: an
	// item-list read's IOSB counts from it to the line's end. In a
	// read-verify read (Verify) it is the cursor's index in the field,
	// one-based in a right-justified field.
	Cursor int

	// A read-verify read's: Verify says it was one, FieldFull that an
	// AUTO_TAB field filled and ended it, OtherWay that it ended in the
	// field's other mode (insert in a left-justified field, overstrike in
	// a right-justified one).
	Verify, FieldFull, OtherWay bool
}

// Editor is one line being edited: New starts it, Key takes each key.
type Editor struct {
	p Params

	// set is the terminator set; explicit says the read gave its own.
	set      Set
	explicit bool

	// editing is line editing on for this read; insert the mode now.
	editing bool
	insert  bool

	// line is the text typed; cursor is the index in it the cursor is
	// at.
	line   []byte
	cursor int

	// startCol is the screen column where the line begins (after the
	// prompt).
	startCol int

	// recallPos is how far back the line shown is in p.Recall: -1 for
	// the line being typed, 0 for the newest recalled line.
	recallPos int

	// quote says Ctrl/V was the last key.
	quote bool

	// esc is the escape sequence being typed.
	esc scanner

	// utf holds the bytes of a UTF-8 character still being typed, and
	// utfNeed is how many it takes in all.
	utf     []byte
	utfNeed int

	// out is the echo collected for the key being handled.
	out []byte

	done   bool
	result Result

	// newRow says the line's end was echoed as a new row (Column).
	newRow bool

	// v is a read-verify read's field (verify.go); nil for any other.
	v *verifyState
}

// New starts a line, and returns it with its first echo: the prompt, and
// the starting text if there is any.
func New(p Params) (*Editor, []byte) {
	e := &Editor{p: p, recallPos: -1, insert: p.Insert}

	if p.Terminators != nil {
		e.set, e.explicit = *p.Terminators, true
	} else {
		e.set = DefaultSet()
	}

	e.editing = p.Editing && !p.NoEcho && !p.NoFilter && !p.PassAll && !p.Key && p.Verify == nil
	e.startCol = e.columnAfter(p.Column, p.Prompt)
	if p.Verify != nil {
		e.out = append(e.out, p.Prompt...)
		e.startVerify()

		return e, e.take()
	}

	if p.Preloaded && p.Initial != "" {
		return e, e.preload()
	}

	e.out = append(e.out, p.Prompt...)

	if p.Initial != "" {
		e.replace(0, 0, e.fit([]byte(p.Initial)))
		e.cursor = len(e.line)
	}

	return e, e.take()
}

// preload starts the line with a TRM$_INISTRNG (Params.Preloaded), and
// returns the first echo.
func (e *Editor) preload() []byte {
	text := []byte(e.p.Initial)
	if e.p.MaxLen > 0 && len(text) > e.p.MaxLen {
		text = text[:e.p.MaxLen]
	}

	if from := e.p.EchoFrom; from > 0 {
		// The prompt and the text before the nth character are on the
		// screen already: only the rest is echoed, from where they leave
		// the cursor.
		from = min(from-1, len(text))
		e.line = text

		if !e.p.NoEcho {
			e.out = append(e.out, e.render(text, e.layout(text), from, len(text), false)...)
		}
	} else {
		e.out = append(e.out, e.p.Prompt...)
		e.replace(0, 0, text)
	}

	e.cursor = len(e.line)

	if e.p.MaxLen > 0 && len(e.line) >= e.p.MaxLen {
		e.finish(nil, Full)
	}

	return e.take()
}

// Key takes one key, and returns what to echo and whether the line has
// ended (Result has it then). A key after the end is ignored.
func (e *Editor) Key(b byte) (echo []byte, done bool) {
	if !e.done {
		e.key(b)
	}

	return e.take(), e.done
}

// Result is the finished line: valid once Key has reported it done.
func (e *Editor) Result() Result { return e.result }

// Done reports whether the line has ended. A read can end before any key
// does: an initial string that fills the buffer (Params.Preloaded) ends
// it as New starts it, and its caller asks Done before waiting for keys.
func (e *Editor) Done() bool { return e.done }

// Line is the text typed so far: a read-verify read's field.
func (e *Editor) Line() string {
	if e.v != nil {
		return string(e.v.field)
	}

	return string(e.line)
}

// Cursor is the cursor's index in the line (in a read-verify read's
// field).
func (e *Editor) Cursor() int {
	if e.v != nil {
		return e.v.pos
	}

	return e.cursor
}

// Verifying reports whether the read is a read-verify read, which a
// write that breaks through ends (SS$_OPINCOMPL) rather than redisplays.
func (e *Editor) Verifying() bool { return e.v != nil }

// Column is the screen column the cursor is at after the echo so far:
// where the terminal's next output starts, for a caller that formats its
// own output after it (wrapping at the width, expanding tabs). A line
// ended by Return or Ctrl/Z is at the start of a new row; with no echo,
// the cursor stayed after the prompt.
func (e *Editor) Column() int {
	switch {
	case e.v != nil:
		// Each position of a field is a column; a right-justified
		// field's cursor is after it.
		return e.startCol + e.v.pos
	case e.done && e.newRow:
		return 0
	case e.p.NoEcho:
		return e.startCol
	}

	return e.layout(e.line)[e.cursor].col
}

// Inserting reports whether the editor is in insert mode, not
// overstrike.
func (e *Editor) Inserting() bool { return e.insert }

// Redisplay is the echo that shows the prompt and the line again, the
// cursor where it was, on a screen whose cursor is at the start of an
// empty row: after a broadcast message, say. With no echo, it is only the
// prompt.
func (e *Editor) Redisplay() []byte {
	if s := e.v; s != nil {
		e.out = append(e.out, e.p.Prompt...)
		e.write(e.showField(0, len(s.field)) + lefts(len(s.field)-s.pos))

		return e.take()
	}

	e.redisplay()

	return e.take()
}

// take returns the echo collected, and forgets it.
func (e *Editor) take() []byte {
	out := e.out
	e.out = nil

	return out
}

// write adds s to the echo, unless nothing is echoed.
func (e *Editor) write(s string) {
	if !e.p.NoEcho {
		e.out = append(e.out, s...)
	}
}

// key handles one key: the escape sequence or UTF-8 character it
// continues, if any, then the key itself.
func (e *Editor) key(b byte) {
	if e.v != nil {
		e.verifyKey(b)

		return
	}

	if e.esc.active() {
		// In the middle of an escape sequence a control character is
		// passed over, but Return, which makes the sequence a bad one and
		// is its last byte, and ESC, which starts another (the probe: ESC
		// [ Ctrl/A, then Return, ended an IO$M_ESCAPE read with
		// SS$_BADESCAPE, the terminator ESC [ CR; unconfirmed for other
		// control characters).
		if b < 0x20 && b != keyCR && b != keyEscape {
			return
		}

		switch e.esc.add(b) {
		case escMore:
			e.escapeFilled()
		case escComplete:
			seq := slices.Clone(e.esc.seq)
			e.esc.reset()
			e.sequence(seq)
		case escBad:
			seq := slices.Clone(e.esc.seq)
			e.esc.reset()

			if e.p.Escape || e.p.Key {
				e.finish(seq, BadEscape)

				return
			}

			// The sequence is dropped; the byte that broke it is a key of
			// its own.
			e.key(b)
		}

		return
	}

	if len(e.utf) > 0 {
		if b >= 0x80 && b <= 0xBF {
			e.utf = append(e.utf, b)
			if len(e.utf) == e.utfNeed {
				c := e.utf
				e.utf = nil
				e.data(c)
			}

			return
		}

		// Not UTF-8 after all: each byte held is a character of its own
		// (DEC's 8-bit Multinational characters are single bytes).
		held := e.utf
		e.utf = nil

		for _, h := range held {
			if e.done {
				return
			}

			e.data([]byte{h})
		}

		if e.done {
			return
		}
	}

	if e.quote {
		e.quote = false
		e.quoted(b)

		return
	}

	if !e.p.PassAll && (b == keyEscape || b == keyCSI || b == keySS3) {
		e.esc.start(b)
		e.escapeFilled()

		return
	}

	if !e.p.PassAll {
		if n := utf8Length(b); n > 1 {
			e.utf, e.utfNeed = []byte{b}, n

			return
		}
	}

	e.single(b)
}

// utf8Length is how many bytes a UTF-8 character that begins with b has,
// or 1 for a byte that begins none.
func utf8Length(b byte) int {
	switch {
	case b >= 0xC2 && b <= 0xDF:
		return 2
	case b >= 0xE0 && b <= 0xEF:
		return 3
	case b >= 0xF0 && b <= 0xF4:
		return 4
	}

	return 1
}

// single handles a key that is one byte, neither in an escape sequence
// nor part of a UTF-8 character.
func (e *Editor) single(b byte) {
	if e.p.Key && isControl(b) {
		e.finish([]byte{b}, Terminated)

		return
	}

	if e.editing {
		switch {
		case b == keyCtrlB && e.p.NoRecall:
			if e.set.Has(b) {
				e.finish([]byte{b}, Terminated)
			}
		case editingKeys[b]:
			e.edit(b)
		case e.explicit && e.set.Has(b), !e.explicit && (b == keyCR || b == keyCtrlZ):
			// A read's own terminator set is the whole of it: VMS 7.1's
			// driver went on past Return in an item-list read whose set
			// was Ctrl/G alone (testdata/get190b's Q21).
			e.finish([]byte{b}, Terminated)
		case b == keyCR:
			e.returnAsData()
		case isControl(b) && b != keyTab:
			// A control key with no editing function does nothing (the
			// I/O User's Reference Manual, 5.1.1.6).
		default:
			e.data([]byte{b})
		}

		return
	}

	if !e.p.PassAll {
		switch {
		case b == keyCtrlX:
			e.cancelLine(true)

			return
		case e.p.NoFilter:
		case b == keyDEL:
			e.deleteLeft()

			return
		case b == keyCtrlU:
			e.cancelLine(false)

			return
		case b == keyCtrlR:
			e.write(echoes.newLine)
			e.redisplay()

			return
		}
	}

	if e.set.Has(b) {
		e.finish([]byte{b}, Terminated)

		return
	}

	e.data([]byte{b})
}

// quoted handles the key after Ctrl/V, which "turns off some of the line
// editing function keys" (the User's Manual, table 2-4): a terminator
// ends the line, as it would with no editing; DEL, Ctrl/U, and Ctrl/X
// keep their meanings; any other control key does nothing.
func (e *Editor) quoted(b byte) {
	switch {
	case b == keyDEL || b == keyCtrlU || b == keyCtrlX:
		e.edit(b)
	case b == keyCR || b == keyCtrlZ || e.set.Has(b):
		e.finish([]byte{b}, Terminated)
	case isControl(b) && b != keyTab:
	default:
		e.key(b)
	}
}

// edit handles an editing key, with line editing on.
func (e *Editor) edit(b byte) {
	switch b {
	case keyCtrlA:
		e.insert = !e.insert
	case keyCtrlB:
		e.recall(1)
	case keyCtrlD:
		e.moveLeft()
	case keyCtrlE:
		e.moveTo(len(e.line))
	case keyCtrlF:
		e.moveRight()
	case keyCtrlH:
		e.toRowStart()
	case keyCtrlJ:
		e.deleteWord()
	case keyCtrlR:
		if e.hasPrompt() {
			e.redrawInPlace(false, true)
		} else {
			e.write(echoes.newLine)
			e.redisplay()
		}
	case keyCtrlU, keyCtrlX:
		start := e.rowStart(e.layout(e.line))

		switch {
		case e.p.NoEcho:
			e.dropQuietly()
		case start >= e.cursor:
		case e.promptRow():
			// On the prompt's row VMS writes the prompt and what is left
			// of the line again (the probe).
			e.line = slices.Clone(e.line[e.cursor:])
			e.cursor = 0
			e.redrawInPlace(false, true)
		case e.layout(e.line)[start].row > 0:
			e.eraseRowStart(start)
		default:
			e.replace(start, e.cursor, nil)
			e.cursor = start
			e.placeCursor()
		}
	case keyCtrlV:
		e.quote = true
	case keyDEL:
		e.deleteLeft()
	}
}

// escapeFilled ends the line when the escape sequence begun, which will
// end it, has filled the buffer's room: its rest is left typed ahead.
// VMS 7.1 stored ESC O of PF1 in the last two bytes, SS$_PARTESCAPE,
// and the P went to the next read (testdata/get190b's Q05).
func (e *Editor) escapeFilled() {
	if !e.p.Escape || e.p.Key || e.p.MaxLen <= 0 || len(e.esc.seq) < e.p.MaxLen+e.p.EscapeRoom-len(e.line) {
		return
	}

	seq := slices.Clone(e.esc.seq)
	e.esc.reset()
	e.finish(seq, PartEscape)
}

// sequence handles a complete escape sequence.
func (e *Editor) sequence(seq []byte) {
	if e.p.Key {
		e.finish(seq, Terminated)

		return
	}

	body, known := body(seq)

	// F6 and F10 are keys of their own, Ctrl/C and Ctrl/Z, unless the
	// read takes escape sequences as they come.
	if known && (e.editing || !e.p.Escape) {
		switch body {
		case seqF6:
			e.finish(seq, Interrupt)

			return
		case seqF10:
			e.single(keyCtrlZ)

			return
		}
	}

	// Up and Down end a read that doesn't echo, as Return does: VMS's
	// SET PASSWORD went on to its next prompt at Up (testdata/mu151's
	// case P06). Nothing is recalled into a line no one can see.
	if known && e.p.NoEcho && (body == seqUp || body == seqDown) {
		e.finish(seq, Terminated)

		return
	}

	if known && e.editing {
		switch body {
		case seqUp:
			if e.p.NoRecall {
				e.single(keyCtrlB)

				return
			}

			e.recall(1)

			return
		case seqDown:
			e.recall(-1)

			return
		case seqLeft:
			e.moveLeft()

			return
		case seqRight:
			e.moveRight()

			return
		case seqF12:
			e.edit(keyCtrlH)

			return
		case seqF13:
			e.edit(keyCtrlJ)

			return
		case seqF14:
			e.edit(keyCtrlA)

			return
		}
	}

	// A CLI's read takes escape sequences whether line editing is on or
	// off, as VMS's DCL reads: with it off, Up and Down still recall from
	// the CLI's buffer, and any other sequence ends the line (the CLI
	// prompts again with it; testdata/tt143's case B03).
	if known && !e.editing && e.p.CLIRecall {
		switch body {
		case seqUp:
			e.recall(1)

			return
		case seqDown:
			e.recall(-1)

			return
		}
	}

	if e.p.Escape || e.p.CLIRecall && !e.p.DropSequences {
		e.finish(seq, Terminated)
	}

	// Otherwise the sequence is dropped: VMS 7.1's RMS read of a terminal
	// with line editing on and escape sequences off took AB, PF1, and X
	// as ABX (testdata/get190's G21); and an arrow key in a read that
	// neither edits nor takes escape sequences.
}

// data puts a character (one byte, or one UTF-8 character) into the line
// at the cursor: inserted, or over the character there in overstrike
// mode. The line ends when it is full.
func (e *Editor) data(c []byte) {
	if e.p.Key {
		e.line = append(e.line, c...)
		e.finish(nil, Full)

		return
	}

	if e.p.Upcase && len(c) == 1 && c[0] >= 'a' && c[0] <= 'z' {
		c = []byte{c[0] - ('a' - 'A')}
	}

	if e.overstrike(c) {
		return
	}

	end := e.cursor
	if !e.insert && e.cursor < len(e.line) {
		end += runeLength(e.line[e.cursor:])
	} else if e.cursor < len(e.line) && bytes.IndexByte(e.line[e.cursor:], keyTab) >= 0 {
		// "You cannot insert a character ... if a tab follows the current
		// cursor position" (the I/O User's Reference Manual, 5.1.1.1).
		e.write(echoes.bell)

		return
	}

	if !e.replace(e.cursor, end, c) {
		e.write(echoes.bell)

		return
	}

	e.cursor += len(c)
	e.placeCursor()

	if e.p.MaxLen > 0 && len(e.line) >= e.p.MaxLen {
		e.finish(nil, Full)
	}
}

// returnAsData takes Return in a line editing read whose own terminator
// set doesn't have it: it is stored at the end of the line, as data, and
// echoed as a new line (VMS 7.1 stored "a\rb" for a, Return, b, and
// Ctrl/G, the set Ctrl/G alone, echoing "a\r\nb": testdata/get190b's
// Q21). Decided here, unconfirmed: it goes at the line's end whatever the
// cursor, and the editor takes the next row as the line's, so that
// editing back across it isn't shown as VMS would show it.
func (e *Editor) returnAsData() {
	e.line = append(e.line, keyCR)
	e.cursor = len(e.line)
	e.write("\r\n")

	if e.p.MaxLen > 0 && len(e.line) >= e.p.MaxLen {
		e.finish(nil, Full)
	}
}

// overstrike puts c over the character at the cursor, in overstrike mode,
// when both take one column on the cursor's row: only c is echoed (the
// probe). It reports false, changing nothing, for any other case.
func (e *Editor) overstrike(c []byte) bool {
	if e.insert || e.cursor >= len(e.line) {
		return false
	}

	ps := e.layout(e.line)
	n := runeLength(e.line[e.cursor:])
	col := ps[e.cursor].col

	if e.charWidth(col, e.line[e.cursor:e.cursor+n]) != 1 || e.charWidth(col, c) != 1 ||
		ps[e.cursor+n].row != ps[e.cursor].row {
		return false
	}

	e.line = slices.Concat(e.line[:e.cursor], c, e.line[e.cursor+n:])
	e.cursor += len(c)
	e.write(string(c))

	if e.p.MaxLen > 0 && len(e.line) >= e.p.MaxLen {
		e.finish(nil, Full)
	}

	return true
}

// moveLeft moves the cursor one character left, not past the start of
// its row.
func (e *Editor) moveLeft() {
	if e.cursor > e.rowStart(e.layout(e.line)) {
		e.moveTo(e.cursor - lastRuneLength(e.line[:e.cursor]))
	}
}

// moveRight moves the cursor one character right, not past the end.
func (e *Editor) moveRight() {
	if e.cursor < len(e.line) {
		e.moveTo(e.cursor + runeLength(e.line[e.cursor:]))
	}
}

// hasPrompt reports whether the read has a prompt that starts at the left
// margin, so that the editor can write it again where VMS does. Without
// one (a program that wrote its own prompt, a read that starts after
// other output) it moves with backspaces instead.
func (e *Editor) hasPrompt() bool {
	return e.p.Column == 0 && len(e.p.Prompt) > 0
}

// promptRow reports whether the cursor is on the prompt's row (hasPrompt).
func (e *Editor) promptRow() bool {
	return e.hasPrompt() && e.rowStart(e.layout(e.line)) == 0
}

// promptTail is the part of the prompt on its last row: what follows its
// last carriage return or line feed. Ctrl/H writes it again after a
// carriage return (testdata/tt143's A07).
func (e *Editor) promptTail() []byte {
	p := e.p.Prompt
	if i := bytes.LastIndexAny(p, "\r\n"); i >= 0 {
		p = p[i+1:]
	}

	return p
}

// promptRowText is the prompt's last row as Ctrl/U's and Ctrl/R's redraw
// writes it: what follows its last line feed, a carriage return after it
// included. VMS 7.1's Ctrl/U wrote DCL's "\r\0$ " again after erasing a
// line typed ahead (testdata/get190b's Q05, V07 to V09).
func (e *Editor) promptRowText() []byte {
	p := e.p.Prompt
	if i := bytes.LastIndexByte(p, '\n'); i >= 0 {
		p = p[i+1:]
	}

	return p
}

// toRowStart moves the cursor to the start of its row (Ctrl/H): VMS
// returns the carriage and, on the prompt's row, writes the prompt again
// (the probe).
func (e *Editor) toRowStart() {
	start := e.rowStart(e.layout(e.line))

	switch {
	case e.promptRow():
		e.write("\r" + string(e.promptTail()))
	case start > 0:
		e.write("\r")
	default:
		e.moveTo(start)

		return
	}

	e.cursor = start
}

// moveTo moves the cursor to index i of the line, on its row.
func (e *Editor) moveTo(i int) {
	ps := e.layout(e.line)
	e.out = append(e.out, e.motion(ps, e.cursor, i)...)
	e.cursor = i
}

// motion is the echo that moves the cursor on its row from index from to
// index to: backspaces left, the characters themselves right.
func (e *Editor) motion(ps []pos, from, to int) []byte {
	if e.p.NoEcho {
		return nil
	}

	switch {
	case to < from:
		return []byte(lefts(ps[from].col - ps[to].col))
	case to > from:
		return e.render(e.line, ps, from, to, false)
	}

	return nil
}

// deleteLeft erases the character left of the cursor (DEL). At the start
// of a row the line wrapped onto, with the cursor at the line's end, it
// erases the last character of the row above and moves there: "To move
// the cursor up to the previous line, use the Delete key" (the User's
// Manual, 2.8.1).
func (e *Editor) deleteLeft() {
	ps := e.layout(e.line)
	start := e.rowStart(ps)

	switch {
	case e.cursor > start && ps[e.cursor].col-ps[e.cursor-lastRuneLength(e.line[:e.cursor])].col == 1:
		// A character of one column: BS SPACE BS, then, in the middle of
		// the line, the rest of it again (the probe).
		n := lastRuneLength(e.line[:e.cursor])
		e.write(echoes.eraseChar)
		e.cursor -= n

		if e.cursor+n == len(e.line) {
			e.line = e.line[:e.cursor]

			return
		}

		e.replace(e.cursor, e.cursor+n, nil)
		e.placeCursor()

	case e.cursor > start:
		n := lastRuneLength(e.line[:e.cursor])
		e.replace(e.cursor-n, e.cursor, nil)
		e.cursor -= n
		e.placeCursor()

	case e.cursor == len(e.line) && e.cursor > 0:
		n := lastRuneLength(e.line)
		to := ps[len(e.line)-n]
		e.line = e.line[:len(e.line)-n]
		e.cursor = len(e.line)

		e.write(echoes.up + "\r")

		if to.col > 0 {
			e.write(echoes.rightN(to.col))
		}

		e.write(echoes.eraseToEnd)
	}
}

// deleteWord erases the word left of the cursor (Ctrl/J): the word
// terminators just before the cursor, then the word before them, not past
// the start of the row.
func (e *Editor) deleteWord() {
	start := e.rowStart(e.layout(e.line))

	j := e.cursor
	for j > start && isWordTerminator(e.line[j-1]) {
		j--
	}

	for j > start && !isWordTerminator(e.line[j-1]) {
		j--
	}

	if j < e.cursor {
		e.replace(j, e.cursor, nil)
		e.cursor = j
		e.placeCursor()
	}
}

// cancelLine is Ctrl/U and Ctrl/X with line editing off: the line is
// dropped. In a read with a prompt the prompt is written again (the I/O
// User's Reference Manual, 5.3.1); otherwise the line is erased from the
// screen.
//
// Ctrl/U writes the prompt as it was first written, and Ctrl/X (ctrlX)
// writes DCL's as its recall does, after three NULs: VMS 7.1 wrote
// "junk\r\n\r\0$ \e[K" for Ctrl/U and "W \"gone\r\n\0\0\0$ \e[K" for
// Ctrl/X (testdata/tt143's B01 and B04).
func (e *Editor) cancelLine(ctrlX bool) {
	if e.p.NoEcho {
		e.dropQuietly()

		return
	}

	if len(e.p.Prompt) > 0 {
		prompt := e.p.Prompt
		if ctrlX {
			prompt = redrawnPrompt(prompt)
		}

		e.line, e.cursor = nil, 0
		e.write(echoes.newLine)
		e.startCol = e.columnAfter(0, prompt)
		e.out = append(e.out, prompt...)
		e.write(echoes.eraseToEnd)

		return
	}

	if e.rowStart(e.layout(e.line)) == 0 {
		e.replace(0, len(e.line), nil)
		e.cursor = 0

		return
	}

	e.line, e.cursor = nil, 0
	e.write(echoes.newLine)
	e.startCol = 0
}

// eraseRowStart is Ctrl/U on a row a wrapped line continues on: the
// row's characters before the cursor, from start, go, and the row is
// drawn again in place, as the prompt's row is (redrawInPlace) with no
// prompt on it: the carriage returned, the row erased, the rest of the
// line, the row erased after it, and the cursor put back. VMS V7.1 wrote
// CR, ESC [K, ESC [K at the end of a line (testdata/mu151's case T04);
// the characters on the rows before stay in the line.
func (e *Editor) eraseRowStart(start int) {
	e.line = slices.Concat(e.line[:start], e.line[e.cursor:])
	e.cursor = start

	e.write("\r" + echoes.eraseToEnd)

	ps := e.layout(e.line)
	e.out = append(e.out, e.render(e.line, ps, start, len(e.line), true)...)
	e.write(echoes.eraseToEnd)
	e.placeCursor()
}

// dropQuietly is Ctrl/U and Ctrl/X in a read with no echo (a password's):
// the line typed so far is dropped, and nothing is written, the prompt
// not again (VMS V7.1 at SET PASSWORD's prompt, testdata/mu151's case
// P06).
func (e *Editor) dropQuietly() {
	e.line, e.cursor = nil, 0
}

// recall shows the line step lines further back in the recall list (1
// for Ctrl/B and Up, -1 for Down). Past the newest line is an empty line;
// past the oldest, nothing changes, but in DCL's buffer.
func (e *Editor) recall(step int) {
	pos := e.recallPos + step

	// Down past the newest line of DCL's buffer shows an empty line each
	// time (the probe): on VMS, DCL draws it again.
	if e.p.CLIRecall && step < 0 && e.recallPos == -1 {
		e.recallLine(nil, false)

		return
	}

	// Up past the oldest line of DCL's buffer shows an empty line too,
	// and again at each Up; Down from there recalls the oldest (VMS
	// V7.1, testdata/mu151's case T05; Down there is govax's choice).
	if e.p.CLIRecall && step > 0 && pos >= len(e.p.Recall) {
		e.recallPos = len(e.p.Recall)
		e.recallLine(nil, true)

		return
	}

	if pos >= len(e.p.Recall) || pos < -1 || (pos == -1 && e.recallPos == -1) {
		return
	}

	e.recallPos = pos

	var text []byte
	if pos >= 0 {
		text = e.fit([]byte(e.p.Recall[len(e.p.Recall)-1-pos]))
	}

	e.recallLine(text, step > 0)
}

// recallLine replaces the whole line with text, the cursor at its end. In
// a read with a prompt (hasPrompt) it is rewritten from the start of the
// cursor's row: the carriage returned,
// the row erased, the prompt, and the text. A line from the driver's own
// recall has the row erased again after the prompt; one from DCL's buffer
// follows recallKey, for Ctrl/B and Up (back). Both as the probe saw.
func (e *Editor) recallLine(text []byte, back bool) {
	if !e.hasPrompt() {
		e.setLine(text)

		return
	}

	e.line = slices.Clone(text)
	e.cursor = len(e.line)

	if e.p.CLIRecall {
		// Ctrl/B and Up end DCL's read, and are echoed as a terminator
		// is, with line editing on; with it off VMS wrote nothing for Up
		// (testdata/tt143's case B03).
		if back && e.editing {
			e.write(echoes.recallKey)
		}

		e.redrawWith(redrawnPrompt(e.promptTail()), false, false)

		return
	}

	e.redrawInPlace(true, false)
}

// setLine replaces the whole line with text, the cursor at its end, in a
// read with no prompt to write again: a line on one row is rewritten in
// place; one that has wrapped is shown again on a new row.
func (e *Editor) setLine(text []byte) {
	if e.rowStart(e.layout(e.line)) == 0 {
		e.replace(0, len(e.line), text)
		e.cursor = len(e.line)

		return
	}

	e.line = slices.Clone(text)
	e.cursor = len(e.line)
	e.write(echoes.newLine)
	e.redisplay()
}

// redrawInPlace writes the prompt and the line again on the cursor's row:
// the carriage returned and the row erased, the prompt's last row, the
// line (a tab as spaces), and the cursor put back. With afterPrompt the
// row is erased again after the prompt; with afterLine, after the line.
// VMS redraws so for Ctrl/R and Ctrl/U with line editing on, and for
// recall (the probe); the rows a wrapped line left stay as they were.
// Ctrl/R and Ctrl/U (afterLine) write the prompt's last row with the
// carriage return that starts it: VMS 7.1 wrote "\r\e[K\r\0$ " for
// Ctrl/U (testdata/tt143's record; get190b's Q05). DCL's recall writes
// the row otherwise (recallLine, redrawnPrompt).
func (e *Editor) redrawInPlace(afterPrompt, afterLine bool) {
	tail := e.promptTail()
	if afterLine {
		tail = e.promptRowText()
	}

	e.redrawWith(tail, afterPrompt, afterLine)
}

// redrawnFill is what VMS's DCL wrote before its prompt when it wrote
// the prompt again on a row begun or erased for it: three NULs, where
// the prompt first written has a carriage return and one
// ("\r\0$ "). VMS 7.1 wrote "\r\e[K\0\0\0$ " for a line recalled, and
// "\r\n\0\0\0$ \e[K" for Ctrl/X with line editing off (testdata/tt143's
// C cases and B04; testdata/mu151's T05). Why three is not known, nor
// why Ctrl/X differs from Ctrl/U there: the prompt is DCL's own, and no
// other prompt's was seen redrawn so.
const redrawnFill = "\x00\x00\x00"

// redrawnPrompt is prompt, a prompt's last row or the whole of it, as it
// is written again for a recalled line or a cancelled one. DCL's, which
// is known by its one NUL (after its carriage return, if prompt has
// it), begins with redrawnFill in place of them. Any other prompt is
// written as it is, the debugger's with its own fill too (unconfirmed:
// no record has the debugger's prompt redrawn).
func redrawnPrompt(prompt []byte) []byte {
	p := bytes.TrimPrefix(prompt, []byte("\r"))
	if len(p) == 0 || p[0] != 0 || (len(p) > 1 && p[1] == 0) {
		return prompt
	}

	return append([]byte(redrawnFill), p[1:]...)
}

// redrawWith is redrawInPlace with tail for the prompt's row.
func (e *Editor) redrawWith(tail []byte, afterPrompt, afterLine bool) {
	e.write("\r" + echoes.eraseToEnd + string(tail))
	e.startCol = e.columnAfter(0, tail)

	if afterPrompt {
		e.write(echoes.eraseToEnd)
	}

	ps := e.layout(e.line)

	if !e.p.NoEcho {
		e.out = append(e.out, e.render(e.line, ps, 0, len(e.line), true)...)
	}

	if afterLine {
		e.write(echoes.eraseToEnd)
	}

	if ps[e.cursor].row != ps[len(e.line)].row {
		e.cursor = len(e.line)
	}

	e.write(lefts(ps[len(e.line)].col - ps[e.cursor].col))
}

// redisplay writes the prompt and the line, the cursor where it was, from
// the start of an empty row (Ctrl/R, after its new line). If the cursor's
// character is no longer on the last row, the cursor goes to the end.
func (e *Editor) redisplay() {
	e.startCol = e.columnAfter(0, e.p.Prompt)
	e.out = append(e.out, e.p.Prompt...)

	if e.p.NoEcho {
		return
	}

	ps := e.layout(e.line)
	e.out = append(e.out, e.render(e.line, ps, 0, len(e.line), false)...)

	if ps[e.cursor].row != ps[len(e.line)].row {
		e.cursor = len(e.line)
	}

	e.write(lefts(ps[len(e.line)].col - ps[e.cursor].col))
}

// fit is text cut to fit in the line: shorter than MaxLen, so that the
// line isn't full before a key is typed.
func (e *Editor) fit(text []byte) []byte {
	if e.p.MaxLen > 0 && len(text) >= e.p.MaxLen {
		text = text[:e.p.MaxLen-1]
	}

	return text
}

// finish ends the line with terminator, for reason, and echoes the
// terminator: Return as a new line, Ctrl/Z as Exit (Notice) and a new
// line, any other character as itself (the probe: Ctrl/A, Ctrl/D, and DEL
// ending lines were echoed so), an escape sequence not at all.
func (e *Editor) finish(terminator []byte, reason Reason) {
	if reason == Terminated && len(terminator) > 1 && e.p.MaxLen > 0 && !e.p.Key {
		if room := e.p.MaxLen + e.p.EscapeRoom - len(e.line); len(terminator) > room {
			terminator, reason = terminator[:max(room, 0)], PartEscape
		}
	}

	if len(terminator) == 1 && !e.p.TrmNoEcho && !e.p.NoEcho {
		switch terminator[0] {
		case keyCR:
			e.write(echoes.newLine)
			e.newRow = true
		case keyCtrlZ:
			e.write(Notice("Exit", e.p.ANSI) + echoes.newLine)
			e.newRow = true
		default:
			e.write(string(terminator))
		}
	}

	e.done = true
	e.result = Result{Line: slices.Clone(e.line), Terminator: terminator, Reason: reason, Cursor: e.cursor}
}
