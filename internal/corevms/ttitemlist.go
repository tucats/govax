package corevms

import (
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/ttline"
	"github.com/tucats/govax/internal/vmsdef"
)

// Item-list reads (docs/planning/PHASE-190 - terminal GET.md, subtask 6):
// IO$_READVBLK!IO$M_EXTEND, the terminal driver's "expanded" read. Its
// arguments are
//
//	p1  buffer address          p5  item list address
//	p2  buffer size             p6  item list length, in bytes
//	p3  the access mode the list is probed at (unused: govax reads it
//	    as the caller)
//
// and everything else the read does comes from the item list, a series of
// 12-byte descriptors (the I/O User's Reference Manual, 5.3.1.3):
//
//	word 0  buffer length       long 4  value, or a string's address
//	word 2  item code (TRM$_)   long 8  0
//
// Each item is one of $TRMDEF's TRM$_ codes:
//
//   - TRM$_MODIFIERS: TRM$M_TM_ bits, the read's modifiers; most are the
//     IO$M_ bits of the same names, at the same places (NOECHO, TIMED,
//     CVTLOW, NOFILTR, DSABLMBX, PURGE, TRMNOECHO, ESCAPE), and NOEDIT
//     and NORECALL turn line editing and recall off for this read. The
//     rest are read-verify mode's (verifyRead).
//   - TRM$_PROMPT: the prompt, as IO$_READPROMPT's.
//   - TRM$_TERM: the terminator set: with a length of 0 the value is the
//     short form's mask of control characters, else the mask is length
//     bytes at the address.
//   - TRM$_TIMEOUT: seconds between keys, which makes the read timed.
//   - TRM$_INISTRNG: the line's starting text, the cursor after it, and
//     TRM$_INIOFFSET the index in it where its echo starts.
//   - TRM$_ESCTRMOVR: how many bytes of the buffer are kept for an
//     escape sequence that ends the read, not for data.
//   - TRM$_EDITMODE: TRM$K_EM_DEFAULT, the read above, or
//     TRM$K_EM_RDVERIFY, read-verify mode (TRM$_PICSTRNG, TRM$_FILLCHR,
//     TRM$_ALTECHSTR).
//
// The IOSB is a read's, but its second longword's high bytes are three:
// the status byte (statusByte: all ones but in read verify with ARROWS
// or TOGGLE), the terminator's size, then how far the cursor was from the
// line's end when the read ended (drivenReadStatus).
//
// $QIO refuses with SS$_BADPARAM, the request never queued, as VMS 7.1
// did (testdata/get190b's Q10 to Q18): a list that isn't a whole number
// of items, an item code that isn't one of $TRMDEF's or comes twice, a
// modifier bit the manual doesn't name, a length that must be 0 and
// isn't, another modifier beside IO$M_EXTEND, an edit mode that isn't
// one, and ESCTRMOVR or an initial string larger than the buffer. Decided
// here and unconfirmed: an INIOFFSET past the initial text is its end.

// trmCode is a $TRMDEF value by name: ProbedDefinitions holds VMS 7.1's.
func trmCode(name string) uint32 {
	v, ok := vmsdef.ProbedDefinitions[name]
	if !ok {
		panic("corevms: no $TRMDEF symbol " + name)
	}

	return v
}

// The item codes.
var (
	trmModifiers = trmCode("TRM$_MODIFIERS")
	trmEditMode  = trmCode("TRM$_EDITMODE")
	trmTimeout   = trmCode("TRM$_TIMEOUT")
	trmTerm      = trmCode("TRM$_TERM")
	trmPrompt    = trmCode("TRM$_PROMPT")
	trmIniString = trmCode("TRM$_INISTRNG")
	trmPicString = trmCode("TRM$_PICSTRNG")
	trmFillChar  = trmCode("TRM$_FILLCHR")
	trmIniOffset = trmCode("TRM$_INIOFFSET")
	trmAltEcho   = trmCode("TRM$_ALTECHSTR")
	trmEscOver   = trmCode("TRM$_ESCTRMOVR")
)

// The edit modes.
var (
	trmEditDefault  = trmCode("TRM$K_EM_DEFAULT")
	trmEditRdVerify = trmCode("TRM$K_EM_RDVERIFY")
)

// The TRM$_MODIFIERS bits.
var (
	tmNoEcho    = trmCode("TRM$M_TM_NOECHO")
	tmTimed     = trmCode("TRM$M_TM_TIMED")
	tmCvtLow    = trmCode("TRM$M_TM_CVTLOW")
	tmNoFiltr   = trmCode("TRM$M_TM_NOFILTR")
	tmDsablMbx  = trmCode("TRM$M_TM_DSABLMBX")
	tmPurge     = trmCode("TRM$M_TM_PURGE")
	tmTrmNoEcho = trmCode("TRM$M_TM_TRMNOECHO")
	tmEscape    = trmCode("TRM$M_TM_ESCAPE")
	tmNoEdit    = trmCode("TRM$M_TM_NOEDIT")
	tmNoRecall  = trmCode("TRM$M_TM_NORECALL")

	// Read-verify mode's.
	tmRJust     = trmCode("TRM$M_TM_R_JUST")
	tmAutoTab   = trmCode("TRM$M_TM_AUTO_TAB")
	tmArrows    = trmCode("TRM$M_TM_ARROWS")
	tmTermArrow = trmCode("TRM$M_TM_TERM_ARROW")
	tmTermDel   = trmCode("TRM$M_TM_TERM_DEL")
	tmToggle    = trmCode("TRM$M_TM_TOGGLE")
	tmOtherWay  = trmCode("TRM$M_TM_OTHERWAY")
	tmNoClear   = trmCode("TRM$M_TM_NOCLEAR")
)

// The bits of a read-verify read's IOSB status byte (IOSB+5).
var (
	trmStFieldFull = trmCode("TRM$V_ST_FIELD_FULL")
	trmStOtherWay  = trmCode("TRM$V_ST_OTHERWAY")
)

// tmKnown is every modifier bit the manual names; any other is an error.
var tmKnown = tmNoEcho | tmTimed | tmCvtLow | tmNoFiltr | tmDsablMbx | tmPurge | tmTrmNoEcho |
	tmEscape | tmNoEdit | tmNoRecall | tmRJust | tmAutoTab | tmArrows | tmTermArrow | tmTermDel |
	tmToggle | tmOtherWay | tmNoClear

// itemSize is one item descriptor's size.
const itemSize = 12

// readItem is one item descriptor: its buffer length, code, and value
// (the immediate value, or a string's address).
type readItem struct {
	length uint16
	code   uint32
	value  uint32
}

// itemListRead is IO$_READVBLK!IO$M_EXTEND: the read its item list
// describes (see this file's opening comment).
func (env *Environment) itemListRead(req *ioRequest) (ioStatus, uint32) {
	if req.modifiers != ioModExtend {
		return ioStatus{}, ssBadParam
	}

	items, reject := env.readItems(req.p[4], req.p[5])
	if reject != 0 {
		return ioStatus{}, reject
	}

	q := &qioRead{
		buf:      req.p[0],
		size:     req.p[1] & 0xFFFF,
		extended: true,
		passAll:  req.function == ioTTYReadAll || req.function == ioTTYReadPAll,
	}
	q.set[0] = defaultTerminators

	if reject := env.applyItems(q, items); reject != 0 {
		return ioStatus{}, reject
	}

	return env.terminalRead(req, q)
}

// readItems reads the item list of length bytes at addr: SS$_ACCVIO if
// it can't be read, SS$_BADPARAM if it isn't whole items or names an
// item twice.
func (env *Environment) readItems(addr, length uint32) ([]readItem, uint32) {
	if length%itemSize != 0 {
		return nil, ssBadParam
	}

	var items []readItem

	seen := map[uint32]bool{}

	for a := addr; a < addr+length; a += itemSize {
		n, err := env.mem.LoadWord(env.cpu, a)
		if err != nil {
			return nil, ssAccVio
		}

		code, err := env.mem.LoadWord(env.cpu, a+2)
		if err != nil {
			return nil, ssAccVio
		}

		value, err := env.mem.LoadLongword(env.cpu, a+4)
		if err != nil {
			return nil, ssAccVio
		}

		if seen[uint32(code)] {
			return nil, ssBadParam
		}

		seen[uint32(code)] = true
		items = append(items, readItem{length: n, code: uint32(code), value: value})
	}

	return items, 0
}

// applyItems sets q from items: 0, or the status that rejects the read.
func (env *Environment) applyItems(q *qioRead, items []readItem) uint32 {
	offsetSet := false

	for _, it := range items {
		switch it.code {
		case trmModifiers:
			if it.length != 0 || it.value&^tmKnown != 0 {
				return ssBadParam
			}

			m := it.value
			q.noEcho = m&tmNoEcho != 0
			q.trmNoEcho = m&tmTrmNoEcho != 0
			q.noFilter = m&tmNoFiltr != 0
			q.escape = m&tmEscape != 0
			q.upcase = m&tmCvtLow != 0
			q.purge = m&tmPurge != 0
			q.noEdit = m&tmNoEdit != 0
			q.noRecall = m&tmNoRecall != 0
			q.timed = q.timed || m&tmTimed != 0
			q.modifiers = m

		case trmEditMode:
			if it.length != 0 {
				return ssBadParam
			}

			switch it.value {
			case trmEditDefault:
			case trmEditRdVerify:
				q.verify = true
			default:
				return ssBadParam
			}

		case trmPrompt, trmIniString, trmPicString, trmAltEcho:
			text, err := loadBytes(env, it.value, int(it.length))
			if err != nil {
				return ssAccVio
			}

			switch it.code {
			case trmPrompt:
				q.prompt = text
			case trmIniString:
				q.initial = text
			case trmPicString:
				q.picture = text
			default:
				q.altEcho = text
			}

		case trmTerm:
			set, ok := env.terminatorMask(it.length, it.value)
			if !ok {
				return ssAccVio
			}

			q.set, q.ownSet = set, true

		case trmTimeout:
			q.timed, q.seconds = true, it.value

		case trmIniOffset:
			q.echoFrom, offsetSet = int(min(it.value, 0xFFFF)), true

		case trmEscOver:
			q.escapeRoom = int(min(it.value, 0xFFFF))

		case trmFillChar:
			q.fill, q.fillSet = it.value, true

		default:
			return ssBadParam
		}
	}

	// ESCTRMOVR, or an initial string, past the buffer is refused (VMS
	// 7.1 refused an INISTRNG of 6 for a buffer of 3: testdata/get190b's
	// Q17), and so is an INIOFFSET past the initial string. A default-mode
	// read's offset is one-based, and one past the string echoes none of
	// it (Q29: 4 for "abc" taken, Q28: 5 refused); a read-verify field's
	// is an index into the field, its end the last (unconfirmed past it).
	last := len(q.initial)
	if !q.verify {
		last++
	}

	if q.escapeRoom > int(q.size) || len(q.initial) > int(q.size) || q.echoFrom > last {
		return ssBadParam
	}

	// A read-verify field with no INIOFFSET starts at its end (V20, V21,
	// V24: the first character typed its terminator).
	if q.verify && !offsetSet {
		q.echoFrom = len(q.initial)
	}

	if q.verify {
		return env.verifyRead(q)
	}

	return 0
}

// verifyRead checks a read-verify read (TRM$K_EM_RDVERIFY) and makes its
// field (q.field): 0 when it can go ahead. The initial and picture
// strings must both be there, as long as each other (the manual's
// TRM$_INISTRNG and TRM$_PICSTRNG), and the field must fit in the buffer
// (VMS 7.1: testdata/get190b's V17 to V19); else SS$_BADPARAM. So are
// modifiers that don't go together, as VMS 7.1 refused them: OTHERWAY
// without TOGGLE (the manual: "TRM$M_TM_TOGGLE must equal 1"), TOGGLE
// without ARROWS, and TOGGLE or ARROWS in a right-justified field (V23,
// V30 to V32, V35, V37). TRM$_FILLCHR's
// first byte is the clear character, its second the fill; without it
// both are spaces (V13).
func (env *Environment) verifyRead(q *qioRead) uint32 {
	if q.initial == "" || len(q.picture) != len(q.initial) || len(q.initial) > int(q.size) {
		return ssBadParam
	}

	m := q.modifiers
	switch {
	case m&tmOtherWay != 0 && m&tmToggle == 0,
		m&tmToggle != 0 && m&tmArrows == 0,
		m&tmRJust != 0 && m&(tmToggle|tmArrows) != 0:
		return ssBadParam
	}

	clear, fill := byte(' '), byte(' ')
	if q.fillSet {
		clear, fill = byte(q.fill), byte(q.fill>>8)
	}

	q.field = &ttline.Verify{
		Picture:      []byte(q.picture),
		Fill:         fill,
		Clear:        clear,
		RightJustify: m&tmRJust != 0,
		AutoTab:      m&tmAutoTab != 0,
		Arrows:       m&tmArrows != 0,
		TermArrow:    m&tmTermArrow != 0,
		TermDel:      m&tmTermDel != 0,
		Toggle:       m&tmToggle != 0,
		OtherWay:     m&tmOtherWay != 0,
		NoClear:      m&tmNoClear != 0,
		AltEcho:      []byte(q.altEcho),
	}

	return 0
}

// TerminalItems is rms.Context's: the read a XABTRM's item list (items,
// length bytes) describes, for a $GET with RAB$V_ETO of at most maxLen
// characters, read by the same rules as an item-list $QIO's; or the
// status refusing it.
func (env *Environment) TerminalItems(items, length uint32, maxLen int) (rms.TerminalRead, uint32) {
	list, reject := env.readItems(items, length)
	if reject != 0 {
		return rms.TerminalRead{}, reject
	}

	q := &qioRead{size: uint32(max(maxLen, 0)), extended: true}
	q.set[0] = defaultTerminators

	if reject := env.applyItems(q, list); reject != 0 {
		return rms.TerminalRead{}, reject
	}

	read := rms.TerminalRead{
		MaxLen:     maxLen,
		Prompt:     q.prompt,
		Timed:      q.timed,
		TimeLimit:  int(min(q.seconds, 1<<30)),
		NoEcho:     q.noEcho,
		Upcase:     q.upcase,
		NoFilter:   q.noFilter,
		Purge:      q.purge,
		TrmNoEcho:  q.trmNoEcho,
		Escape:     q.escape,
		NoEdit:     q.noEdit,
		NoRecall:   q.noRecall,
		Initial:    q.initial,
		EchoFrom:   q.echoFrom,
		EscapeRoom: q.escapeRoom,
		Verify:     q.field,
	}

	if q.ownSet {
		set := [8]uint32(q.set)
		read.Terminators = &set
	}

	return read, 0
}
