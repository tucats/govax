package corevms

import (
	"bufio"
	"slices"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/ttline"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/govax/internal/vmsdef"
)

// The terminal driver (docs/planning/PHASE-26 - more system services.md subtask
// 17): the $QIO functions a terminal (device class DC$_TERM, such as TTA0:)
// supports. A channel reaches its device's Terminal (termobj.go,
// channelTerminal): reads come from that terminal's input stream (the console's
// is the same one DECC$GETS reads, input.go) and writes go to its output
// stream. A terminal device with no Terminal has no line, nobody at it: a write
// of it completes, the output going nowhere, and a read waits, as VMS's did
// (testdata/mu151, case T01; termobj.go's idleTerminal), while its
// characteristics, kept on the device record, can be sensed and set.
//
// # Reading
//
// A terminal read (IO$_READVBLK and its variants) collects typed
// characters into the caller's buffer until one of these ends it:
//
//   - A *terminator* is typed. By default that's any control character
//     (codes 0-31) except backspace, tab, line feed, vertical tab, and
//     form feed — so, in practice, RETURN (carriage return, 13) or
//     CTRL/Z (26). p4 can supply a different set. The terminator isn't
//     part of the data: the transfer count excludes it, and the IOSB
//     reports it separately.
//   - The buffer is full (p2 characters). Then there is no terminator.
//   - With IO$M_TIMED, the time limit passes (see below).
//
// The IOSB of a completed read holds:
//
//	word 0   condition value (SS$_NORMAL, SS$_TIMEOUT, SS$_ENDOFFILE)
//	word 1   the transfer count: how many characters are data, which is
//	         also the terminator's offset in the buffer
//	word 2   the terminator character (0 if none)
//	word 3   the terminator's size (1, or 0 if none)
//
// The host delivers input a line at a time, ending in a newline where
// the terminal would send RETURN. So a host newline is read as a
// carriage return (and a host "\r\n" pair as one carriage return), which
// terminates a read with the default terminators just as RETURN would.
// When the buffer has room, the terminator is also stored after the data.
//
// # Writing
//
// A terminal write (IO$_WRITEVBLK and its variants) sends p2 bytes from
// p1 to the terminal, with optional carriage control from p4 (see
// terminalText). The IOSB's transfer count is the number of bytes.
//
// # Characteristics
//
// IO$_SENSEMODE returns the terminal's current characteristics in the 8-
// or 12-byte buffer at p1, and IO$_SETMODE changes them; IO$_SENSECHAR
// and IO$_SETCHAR do the same for its permanent ones (termchars.go):
//
//	byte 0    device class (DC$_TERM, 66)
//	byte 1    terminal type (TT$_VT100, ...)
//	word 2    page width
//	bytes 4-6 terminal characteristics (TT$M_ bits)
//	byte 7    page length
//	long 8    extended characteristics (TT2$M_ bits), 12-byte form only
//
// They're kept on the device record (iodev.Device): the type in DevType,
// the page width in DevBufSize, bytes 4-7 in DevDepend, and the extended
// characteristics in DevDepend2 — the fields DEFINE/DEVICE sets and SHOW
// DEVICE shows, which are where VMS keeps them too (UCB$B_DEVTYPE,
// UCB$W_DEVBUFSIZ, UCB$L_DEVDEPEND, UCB$L_DEVDEPND2). The permanent set
// is the record's Permanent.
//
// # What the host terminal can't do
//
// govax doesn't own the host's terminal: it reads whatever the host
// delivers. So some modifiers are accepted but can't change anything
// (docs/DEVIATIONS.md):
//
//   - IO$M_NOECHO and IO$M_TRMNOECHO: the host has already echoed the
//     line (or, with redirected input, nothing is echoed at all).
//   - IO$M_TIMED: a time limit of 0 seconds reads only characters
//     already buffered (the common "is anything typed ahead?" poll),
//     ending with SS$_TIMEOUT if they run out before a terminator. A
//     longer limit, p3 seconds, starts when the read's turn comes (its
//     prompt is written); when it runs out, the read gets what has come
//     with SS$_TIMEOUT. The host delivers whole lines, so the limit is
//     the whole read's, where on a driven terminal (driven.go) each key
//     starts it again, as VMS's is the time between characters. With the
//     scheduler off, a read still waits with no limit.
//   - IO$M_NOFILTR, IO$M_REFRESH, IO$M_ESCAPE, IO$M_DSABLMBX, and on
//     writes IO$M_CANCTRLO, IO$M_NOFORMAT, IO$M_BREAKTHRU, and
//     IO$M_ENABLMBX: no line editing, escape sequences, mailboxes,
//     CTRL/O, or output formatting exist to change. A driven terminal
//     (driven.go) acts on the read modifiers, and on the write modifiers
//     but IO$M_ENABLMBX (outq.go).
//   - IO$_SETMODE with IO$M_CTRLCAST or IO$M_CTRLYAST enables a CTRL/C or
//     CTRL/Y AST (ctrlast.go). Other modifiers (IO$M_OUTBAND,
//     IO$M_HANGUP, ...) succeed without doing anything.
//
// The end of the host's input is reported as SS$_ENDOFFILE, with any
// characters read before it as data.

// Terminal function codes and modifiers, from $IODEF.
var (
	ioModCtrlCAST  = ioCode("IO$M_CTRLCAST")
	ioModCtrlYAST  = ioCode("IO$M_CTRLYAST")
	ioModTimed     = ioCode("IO$M_TIMED")
	ioModCvtLow    = ioCode("IO$M_CVTLOW")
	ioModPurge     = ioCode("IO$M_PURGE")
	ioModTypeahead = ioCode("IO$M_TYPEAHDCNT")
	ioModNoEcho    = ioCode("IO$M_NOECHO")
	ioModTrmNoEcho = ioCode("IO$M_TRMNOECHO")
	ioModNoFiltr   = ioCode("IO$M_NOFILTR")
	ioModEscape    = ioCode("IO$M_ESCAPE")
	ioModExtend    = ioCode("IO$M_EXTEND")
)

// The "read all" functions: every key but a terminator is data.
var (
	ioTTYReadAll  = ioCode("IO$_TTYREADALL")
	ioTTYReadPAll = ioCode("IO$_TTYREADPALL")
)

// terminalFunctions is the terminal driver's function table: the read
// variants (virtual, logical, physical block, and the "read all"
// pass-through forms, which differ only in ways the console can't
// express), the prompted read, the write variants, and sense/set mode
// with their older "characteristics" names.
var terminalFunctions = map[uint32]ioFunc{
	ioCode("IO$_READVBLK"):    ttRead,
	ioCode("IO$_READLBLK"):    ttRead,
	ioCode("IO$_READPBLK"):    ttRead,
	ioCode("IO$_TTYREADALL"):  ttRead,
	ioCode("IO$_TTYREADPALL"): ttReadPrompt,
	ioCode("IO$_READPROMPT"):  ttReadPrompt,
	ioCode("IO$_WRITEVBLK"):   ttWrite,
	ioCode("IO$_WRITELBLK"):   ttWrite,
	ioCode("IO$_WRITEPBLK"):   ttWrite,
	ioCode("IO$_SENSEMODE"):   ttSenseMode,
	ioCode("IO$_SENSECHAR"):   ttSenseMode,
	ioCode("IO$_SETMODE"):     ttSetMode,
	ioCode("IO$_SETCHAR"):     ttSetMode,
}

// terminalInputFunctions are the terminal functions that read: their
// completion is terminal input's, with its larger priority boost
// (ioBoost).
var terminalInputFunctions = map[uint32]bool{
	ioCode("IO$_READVBLK"):    true,
	ioCode("IO$_READLBLK"):    true,
	ioCode("IO$_READPBLK"):    true,
	ioCode("IO$_TTYREADALL"):  true,
	ioCode("IO$_TTYREADPALL"): true,
	ioCode("IO$_READPROMPT"):  true,
}

// Control characters the terminal driver treats specially.
const (
	ttBackspace      = 0x08
	ttTab            = 0x09
	ttLineFeed       = 0x0A
	ttVerticalTab    = 0x0B
	ttFormFeed       = 0x0C
	ttCarriageReturn = 0x0D
)

// defaultTerminators is the standard terminator set as a mask of control
// characters (bit n for character n): every one except backspace, tab,
// line feed, vertical tab, and form feed.
const defaultTerminators = ^uint32(1<<ttBackspace | 1<<ttTab | 1<<ttLineFeed | 1<<ttVerticalTab | 1<<ttFormFeed)

// terminatorSet is a read's terminators: a 256-bit mask, bit n for
// character n.
type terminatorSet [8]uint32

func (s *terminatorSet) has(b byte) bool { return s[b/32]&(1<<(b%32)) != 0 }

// terminators reads a read's terminator set from p4:
//
//   - 0: the default set (defaultTerminators).
//   - Otherwise p4 is the address of a quadword. When its first word (a
//     mask size) is 0, this is the "short form": the second longword is
//     the mask for control characters 0-31, and no other character
//     terminates. When it's nonzero, the second longword is the address
//     of a mask of that many bytes, bit n of the whole mask for
//     character n; characters past its end don't terminate.
//
// ok is false if the quadword or the mask can't be read.
func (env *Environment) terminators(p4 uint32) (set terminatorSet, ok bool) {
	if p4 == 0 {
		set[0] = defaultTerminators

		return set, true
	}

	size, err := env.mem.LoadWord(env.cpu, p4)
	if err != nil {
		return set, false
	}

	second, err := env.mem.LoadLongword(env.cpu, p4+4)
	if err != nil {
		return set, false
	}

	return env.terminatorMask(size, second)
}

// terminatorMask is a terminator set from its quadword's two parts (or
// an item-list read's TRM$_TERM's length and value): with size 0, second
// is the mask of control characters; otherwise it is the address of a
// mask of size bytes. ok is false if the mask can't be read.
func (env *Environment) terminatorMask(size uint16, second uint32) (set terminatorSet, ok bool) {
	if size == 0 {
		set[0] = second

		return set, true
	}

	for i := uint32(0); i < uint32(min(size, 32)); i++ {
		b, err := env.mem.LoadByte(env.cpu, second+i)
		if err != nil {
			return set, false
		}

		set[i/4] |= uint32(b) << (8 * (i % 4))
	}

	return set, true
}

// ttRead is IO$_READVBLK (and IO$_READLBLK, IO$_READPBLK,
// IO$_TTYREADALL):
//
//	p1  buffer address          p3  time limit, in seconds (IO$M_TIMED)
//	p2  buffer size             p4  terminator set (see terminators)
//
// Modifiers: IO$M_CVTLOW converts lower-case letters to upper case as
// they're stored; IO$M_PURGE discards typed-ahead input first;
// IO$M_TIMED is described in this file's opening comment. See the
// opening comment for how a read ends and what the IOSB holds. With
// IO$M_EXTEND it is an item-list read instead (ttitemlist.go).
func ttRead(env *Environment, req *ioRequest) (ioStatus, uint32) {
	if req.modified(ioModExtend) {
		return env.itemListRead(req)
	}

	return env.qioRead(req, "")
}

// ttReadPrompt is IO$_READPROMPT (and IO$_TTYREADPALL): ttRead, after
// writing the p6-byte prompt at p5 to the terminal. The prompt is written
// as it is, without carriage control.
func ttReadPrompt(env *Environment, req *ioRequest) (ioStatus, uint32) {
	prompt, err := loadBytes(env, req.p[4], int(req.p[5]&0xFFFF))
	if err != nil {
		return ioStatus{}, ssAccVio
	}

	return env.qioRead(req, prompt)
}

// qioRead is a read's description: what its request's arguments and
// modifiers ask for, or what an item-list read's items do
// (itemListRead). Both reads are carried out from it (terminalRead).
type qioRead struct {
	// buf and size are the buffer, p1 and p2.
	buf, size uint32

	prompt string

	// set is the terminator set; ownSet says the read gave its own (a
	// $QIO's p4, an item list's TRM$_TERM), not the default.
	set    terminatorSet
	ownSet bool

	// The modifiers: IO$M_ bits, or TRM$_MODIFIERS's TRM$M_TM_ bits.
	noEcho, trmNoEcho, noFilter, escape, upcase, purge, passAll bool

	// timed limits the read to seconds between keys; 0 reads the
	// type-ahead only.
	timed   bool
	seconds uint32

	// extended is an item-list read, whose IOSB has the cursor's place
	// (drivenReadStatus). Its own items: noEdit turns line editing off
	// (TRM$M_TM_NOEDIT), noRecall recalling (TRM$M_TM_NORECALL); initial
	// is TRM$_INISTRNG, echoFrom TRM$_INIOFFSET; escapeRoom is
	// TRM$_ESCTRMOVR, the bytes of size kept for an escape sequence
	// that ends the read.
	extended         bool
	noEdit, noRecall bool
	initial          string
	echoFrom         int
	escapeRoom       int

	// Read-verify mode's (TRM$K_EM_RDVERIFY): verify, the TRM$_MODIFIERS
	// bits as given, TRM$_PICSTRNG, TRM$_ALTECHSTR, and TRM$_FILLCHR
	// (fillSet when the list has it); field is the read verifyRead
	// makes of them.
	verify    bool
	modifiers uint32
	picture   string
	altEcho   string
	fill      uint32
	fillSet   bool
	field     *ttline.Verify
}

// maxData is how many bytes of data the read takes: its buffer, less
// the room kept for an escape sequence.
func (q *qioRead) maxData() int { return int(q.size) - q.escapeRoom }

// limit is the read's time limit in VMS time units: seconds when timed,
// else 0 for none. (A limit of 0 seconds is a read of the type-ahead
// alone, which never waits.)
func (q *qioRead) limit() uint64 {
	if !q.timed {
		return 0
	}

	return uint64(q.seconds) * vmsdef.TicksPerSecond
}

// qioRead is a read made by its request's arguments: see ttRead.
func (env *Environment) qioRead(req *ioRequest, prompt string) (ioStatus, uint32) {
	set, ok := env.terminators(req.p[3])
	if !ok {
		return ioStatus{}, ssAccVio
	}

	q := &qioRead{
		buf:       req.p[0],
		size:      req.p[1] & 0xFFFF,
		prompt:    prompt,
		set:       set,
		ownSet:    req.p[3] != 0,
		noEcho:    req.modified(ioModNoEcho),
		trmNoEcho: req.modified(ioModTrmNoEcho),
		noFilter:  req.modified(ioModNoFiltr),
		escape:    req.modified(ioModEscape),
		upcase:    req.modified(ioModCvtLow),
		purge:     req.modified(ioModPurge),
		passAll:   req.function == ioTTYReadAll || req.function == ioTTYReadPAll,
		timed:     req.modified(ioModTimed),
		seconds:   req.p[2],
	}

	return env.terminalRead(req, q)
}

// terminalRead is the body of every read: see ttRead.
func (env *Environment) terminalRead(req *ioRequest, q *qioRead) (ioStatus, uint32) {
	term := env.channelTerminal(req.channel)

	if !env.accessible(q.buf, q.size, vm.AccessWrite) {
		return ioStatus{}, ssAccVio
	}

	if term.drv != nil {
		return env.drivenQIORead(req, term, q)
	}

	r := term.reader(env.System)

	// A zero time limit means "only what's already typed ahead".
	pollOnly := q.timed && q.seconds == 0

	// A purge throws away what was typed before the read was made: not
	// what is typed while it waits.
	if q.purge {
		_, _ = r.Discard(r.Buffered())
	}

	// An item-list read's initial text is shown from its echo offset on,
	// one-based, the prompt with it only from 0 (ttline's preload); a
	// host's terminal can't edit it, so it is the data's start. A
	// read-verify read's field shows its first echoFrom characters.
	prompt := q.prompt + q.initial
	if from := max(q.echoFrom, 0); q.field != nil {
		prompt = q.prompt + q.initial[:min(from, len(q.initial))]
	} else if from > 0 {
		prompt = q.initial[min(from-1, len(q.initial)):]
	}

	if pollOnly {
		term.write(prompt)

		return env.readQIOLine(r, q, true), 0
	}

	// The read waits its turn and for its line (terminal.go): the request
	// stays pending, and completes when the terminal's queue reads it.
	ends := func(b byte) bool { return q.set.has(b) || b == '\n' && q.set.has(ttCarriageReturn) }
	read := func(r *bufio.Reader) ioStatus { return env.readQIOLine(r, q, false) }

	timeout := func(r *bufio.Reader) ioStatus { return env.readQIOLine(r, q, true) }

	if env.queueTerminalRead(req, term, q.maxData(), prompt, ends, read, q.limit(), timeout) {
		return ioStatus{}, ioPending
	}

	return read(r), 0
}

// readQIOLine reads q's line from r into its buffer (checked when the
// request was made), ending at a terminator in its set, and returns the
// request's completion status. With pollOnly it reads only what r
// already holds (SS$_TIMEOUT if that runs out first). The process that
// made the request (the one q's buffer is in) needn't be the one the CPU
// is running when a pending read completes: the characters are stored
// through env's address space.
func (env *Environment) readQIOLine(r *bufio.Reader, q *qioRead, pollOnly bool) ioStatus {
	if q.field != nil {
		return env.readVerifyLine(r, q, pollOnly)
	}

	var (
		data       = []byte(q.initial)
		terminator byte
		status     = uint32(ssNormal)
	)

	size := q.maxData()
	if len(data) > size {
		data = data[:max(size, 0)]
	}

	for len(data) < size {
		if pollOnly && r.Buffered() == 0 {
			status = ssTimeout

			break
		}

		b, err := readTerminalByte(r)
		if err != nil {
			status = ssEndOfFile

			break
		}

		if q.set.has(b) {
			terminator = b

			break
		}

		if q.upcase && b >= 'a' && b <= 'z' {
			b -= 'a' - 'A'
		}

		data = append(data, b)
	}

	count := uint32(len(data))

	var terminatorSize uint32

	if terminator != 0 {
		terminatorSize = 1

		if count < q.size {
			data = append(data, terminator)
		}
	}

	// The buffer was checked when the request was made, so a failure
	// here is a program that unmapped it meanwhile, and VMS would lose
	// the data too.
	_ = env.storeOwn(q.buf, data)

	// The reply typed ends the terminal's line (terminalText).
	env.files.SetLineOpen(false)

	return ioStatus{status: status, count: uint16(count), info: q.statusByte(uint32(terminator) | terminatorSize<<16)}
}

// statusByte gives a default-mode item-list read at a host's terminal
// its IOSB byte 5, all ones (extendedBytes); the cursor is at the line's
// end. A read without IO$M_EXTEND keeps the byte 0. info is the IOSB's
// second longword.
func (q *qioRead) statusByte(info uint32) uint32 {
	if !q.extended {
		return info
	}

	return info | 0xFF00
}

// readVerifyLine is readQIOLine for a read-verify read: the host has
// echoed the line already, so the field's editor (ttline's verify.go)
// takes its characters with its echo thrown away, each checked as it
// comes, until one ends the read.
func (env *Environment) readVerifyLine(r *bufio.Reader, q *qioRead, pollOnly bool) ioStatus {
	e, _ := ttline.New(ttline.Params{Initial: q.initial, EchoFrom: q.echoFrom, Upcase: q.upcase, NoEcho: true,
		Verify: q.field})

	var status uint32

	for done := false; !done; {
		if pollOnly && r.Buffered() == 0 {
			status = ssTimeout

			break
		}

		b, err := readTerminalByte(r)
		if err != nil {
			status = ssEndOfFile

			break
		}

		_, done = e.Key(b)
	}

	res := e.Result()
	if status != 0 {
		res = ttline.Result{Line: []byte(e.Line()), Cursor: e.Cursor(), Verify: true}
	}

	return env.drivenReadStatus(q, drivenResult{res: res, status: status})
}

// drivenQIORead is terminalRead on a driven terminal (driven.go): the
// read's modifiers become the editor's parameters (docs/planning/PHASE-143
// - terminal line editing.md, Decision 9), and its line completes the
// request when the editor finishes it (serviceDriven), or now if the
// type-ahead finishes it and no read is ahead. A timed read with a limit
// of 0 reads the type-ahead alone. A purge empties the type-ahead when
// the read is armed.
func (env *Environment) drivenQIORead(req *ioRequest, term *Terminal, q *qioRead) (ioStatus, uint32) {
	spec := readSpec{
		prompt:     q.prompt,
		maxLen:     q.maxData(),
		qio:        true,
		noEcho:     q.noEcho,
		trmNoEcho:  q.trmNoEcho,
		noFilter:   q.noFilter,
		escape:     q.escape,
		upcase:     q.upcase,
		purge:      q.purge,
		passAll:    q.passAll,
		noEdit:     q.noEdit,
		noRecall:   q.noRecall,
		initial:    q.initial,
		echoFrom:   q.echoFrom,
		preloaded:  q.initial != "",
		escapeRoom: q.escapeRoom,
		verify:     q.field,
	}

	if q.ownSet {
		mask := ttline.Set(q.set)
		spec.terminators = &mask
	}

	finish := func(dr drivenResult) ioStatus { return env.drivenReadStatus(q, dr) }

	if q.timed && q.seconds == 0 {
		return finish(term.drv.poll(spec)), 0
	}

	r := &terminalRead{env: env, prompt: q.prompt, req: req, maxLen: spec.maxLen, spec: spec, finish: finish, limit: q.limit()}

	// With the scheduler off, the read waits here for its line.
	if env.engine == nil {
		term.drv.arm(r)
		dr := term.drv.wait(r)
		term.drv.disarm(r)

		return finish(dr), 0
	}

	sys := env.System
	sys.pushRead(term, r)
	term.promptHead()

	if term.queue[0] == r {
		if dr, ok := term.drv.take(r); ok {
			sys.dropTerminalRead(term, 0)

			return finish(dr), 0
		}
	}

	return ioStatus{}, ioPending
}

// drivenReadStatus stores a driven $QIO read's finished line in q's
// buffer (checked when the request was made), its terminator after it
// where there is room, and returns the request's completion: the transfer
// count, which is the terminator's offset, and the terminator's first
// character and its size, which is more than 1 for an escape sequence
// (the I/O User's Reference Manual, 5.4). The status is SS$_NORMAL,
// SS$_BADESCAPE or SS$_PARTESCAPE for an escape sequence that ended the
// read, or the one the driver gave (SS$_HANGUP after a hang-up,
// SS$_DATAOVERUN, SS$_TIMEOUT).
//
// An item-list read's IOSB has the terminator's size in a byte, and in
// the byte after it how far the cursor was from the line's end when the
// read ended (the manual's Figure 5.15, "Cursor Position from EOL").
func (env *Environment) drivenReadStatus(q *qioRead, dr drivenResult) ioStatus {
	size := int(q.size)
	res := dr.res

	status := uint32(ssNormal)

	switch {
	case dr.status != 0:
		status = dr.status
	case res.Reason == ttline.BadEscape:
		status = ssBadEscape
	case res.Reason == ttline.PartEscape:
		status = ssPartEscape
	}

	data := res.Line
	if len(data) > size {
		data = data[:size]
	}

	count := len(data)
	data = append(slices.Clone(data), res.Terminator[:min(len(res.Terminator), size-count)]...)

	// As readQIOLine: a buffer unmapped meanwhile loses the data.
	_ = env.storeOwn(q.buf, data)

	env.files.SetLineOpen(false)

	// The terminator's first character and its size; a partial escape's
	// size alone (VMS 7.1: %X0002FF00 for ESC O, testdata/get190b's Q05).
	var info uint32
	if len(res.Terminator) > 0 {
		info = uint32(len(res.Terminator)) << 16
		if status != ssPartEscape {
			info |= uint32(res.Terminator[0])
		}
	}

	if q.extended {
		info |= extendedBytes(res, q.field != nil && q.modifiers&(tmArrows|tmToggle) != 0)
	}

	return ioStatus{status: status, count: uint16(count), info: info}
}

// extendedBytes is an item-list read's IOSB bytes 5 and 7, in their
// places in the second longword (the manual's Figure 5.15 and Table
// 5.30). Byte 5 is the status byte, valid (statusValid) only in a
// read-verify read with TRM$M_TM_ARROWS or TRM$M_TM_TOGGLE:
// TRM$V_ST_FIELD_FULL and TRM$V_ST_OTHERWAY; otherwise all ones, as VMS
// 7.1 left it (testdata/get190b's Q01, V01, V06). Byte 7 is the cursor:
// in a default-mode read how far it was from the line's end, in a
// read-verify read its index in the field, but 0 for a field AUTO_TAB
// ended where the status byte isn't valid (V01's %X0000FF00).
func extendedBytes(res ttline.Result, statusValid bool) uint32 {
	if !res.Verify {
		fromEnd := min(max(len(res.Line)-res.Cursor, 0), 0xFF)

		return 0xFF<<8 | uint32(fromEnd)<<24
	}

	cursor := uint32(min(max(res.Cursor, 0), 0xFF))

	if !statusValid {
		if res.Reason == ttline.Full {
			cursor = 0
		}

		return 0xFF<<8 | cursor<<24
	}

	var st uint32
	if res.FieldFull {
		st |= 1 << trmStFieldFull
	}

	if res.OtherWay {
		st |= 1 << trmStOtherWay
	}

	return st<<8 | cursor<<24
}

// readTerminalByte reads one character as a terminal would deliver it:
// a host newline, or a "\r\n" pair, becomes a single carriage return.
func readTerminalByte(r *bufio.Reader) (byte, error) {
	b, err := r.ReadByte()
	if err != nil {
		return 0, err
	}

	switch b {
	case '\n':
		return ttCarriageReturn, nil

	case '\r':
		// Swallow the "\n" of a "\r\n" pair, but only if it has already
		// arrived: waiting for it would block a read that's complete.
		if r.Buffered() > 0 {
			if next, err := r.Peek(1); err == nil && next[0] == '\n' {
				_, _ = r.ReadByte()
			}
		}

		return ttCarriageReturn, nil
	}

	return b, nil
}

// ttWrite is IO$_WRITEVBLK (and IO$_WRITELBLK, IO$_WRITEPBLK):
//
//	p1  buffer address          p4  carriage control (see terminalText)
//	p2  number of bytes
//
// The bytes are written to the channel's terminal with the carriage control's
// prefix and postfix. The IOSB's transfer count is p2.
func ttWrite(env *Environment, req *ioRequest) (ioStatus, uint32) {
	size := req.p[1] & 0xFFFF

	term := env.channelTerminal(req.channel)

	if !env.accessible(req.p[0], size, vm.AccessRead) {
		return ioStatus{}, ssAccVio
	}

	data, err := loadBytes(env, req.p[0], int(size))
	if err != nil {
		return ioStatus{}, ssAccVio
	}

	// The process's record of an open line is its own terminal's: a
	// write to another unit (a channel to TTA1:) leaves it alone.
	var (
		text []byte
		over bool
	)

	if term == env.terminal {
		over = rms.Overprints(req.p[3], env.files.LineOpen())
		text = env.terminalText([]byte(data), req.p[3])
	} else {
		text = otherTerminalText([]byte(data), req.p[3])
	}

	if term.drv != nil {
		return env.drivenWrite(req, term, text, uint16(size), over)
	}

	term.write(string(text))

	return ioStatus{status: ssNormal, count: uint16(size)}, 0
}

// terminalText turns a terminal write's data and carriage control (p4)
// into what the console is sent. There are two forms of carriage
// control, as in an RMS print-format record:
//
//   - Byte 0 nonzero: a FORTRAN carriage-control character. " " (the
//     usual one) is a line; "0" a line after a blank one; "1" a line on a
//     new page; "+" overprints the line before; "$" is a line left open
//     at its end, for a prompt. Any other character acts like " ".
//   - Byte 0 zero: byte 2 is a prefix and byte 3 a postfix, each coded as
//     follows. 0 is nothing. 1-127 is that many new lines (line feeds).
//     With bit 7 set and bit 6 clear, bits 0-4 are a control character
//     (0-31) to write; with bits 7 and 6 set, bits 0-4 select one of the
//     C1 control characters (128-159). Other values are nothing.
//
// VMS writes a line feed before a line and a carriage return after it,
// where govax's terminal is written a line and then a newline, so both
// forms are translated as RMS translates a print file's records
// (rms.PrintTerminalText), and the process's record of whether the last
// line is open (rms.FileTable.LineOpen) kept up to date: a $QIO line and
// a LIB$PUT_OUTPUT line after it are two lines on the screen, as on VMS.
//
// p4 of 0 is no carriage control at all, the usual case for programs
// that put their own carriage returns and line feeds in the data, which
// is sent as it is; the line is open after it unless it ends in a line
// feed.
func (env *Environment) terminalText(data []byte, p4 uint32) []byte {
	if p4 == 0 {
		if len(data) > 0 {
			env.files.SetLineOpen(data[len(data)-1] != '\n')
		}

		return data
	}

	prefix, postfix := byte(p4>>16), byte(p4>>24)
	if c := byte(p4); c != 0 {
		prefix, postfix = rms.FortranPrintControl(c)
	}

	text, open := rms.PrintTerminalText(data, prefix, postfix, env.files.LineOpen())
	env.files.SetLineOpen(open)

	return text
}

// otherTerminalText is terminalText for a terminal not the process's
// own, whose open line the process doesn't keep: a line is taken to
// start at the left margin.
func otherTerminalText(data []byte, p4 uint32) []byte {
	if p4 == 0 {
		return data
	}

	prefix, postfix := byte(p4>>16), byte(p4>>24)
	if c := byte(p4); c != 0 {
		prefix, postfix = rms.FortranPrintControl(c)
	}

	text, _ := rms.PrintTerminalText(data, prefix, postfix, false)

	return text
}

// ttSenseMode is IO$_SENSEMODE (and IO$_SENSECHAR): the terminal's
// current characteristics (its permanent ones for IO$_SENSECHAR; this
// file's opening comment has the layout) go to the buffer at p1, 12 bytes
// if p2 is at least 12 and 8 otherwise. p1 of 0 returns nothing but still
// completes.
//
// With IO$M_TYPEAHDCNT, p1 instead gets the type-ahead count: a word
// holding how many characters are waiting to be read, then the first of
// them (0 if none), in an 8-byte buffer.
func ttSenseMode(env *Environment, req *ioRequest) (ioStatus, uint32) {
	buf := req.p[0]
	d := req.channel.Device

	var data []byte

	if req.modified(ioModTypeahead) {
		// A terminal with no line has nothing typed ahead.
		n, first := 0, byte(0)

		var r *bufio.Reader

		term := env.channelTerminal(req.channel)

		switch {
		case term != nil && term.drv != nil:
			// A driven terminal's type-ahead is the keys no read has
			// taken.
			n, first = term.drv.typeAheadCount()
			n = min(n, 0xFFFF)
		case term != nil:
			r = term.reader(env.System)
			n = min(r.Buffered(), 0xFFFF)

			if n > 0 {
				if peek, err := r.Peek(1); err == nil {
					first = peek[0]
				}
			}
		}

		data = []byte{byte(n), byte(n >> 8), first, 0, 0, 0, 0, 0}
	} else {
		c := currentChars(d)
		if req.function == ioSenseChar {
			c = permanentChars(d)
		}

		data = []byte{
			byte(d.DevClass), byte(c.Type), byte(c.BufSize), byte(c.BufSize >> 8),
			byte(c.Depend), byte(c.Depend >> 8), byte(c.Depend >> 16), byte(c.Depend >> 24),
		}

		if req.p[1] >= 12 {
			data = append(data, byte(c.Depend2), byte(c.Depend2>>8), byte(c.Depend2>>16), byte(c.Depend2>>24))
		}
	}

	if buf != 0 {
		if !env.accessible(buf, uint32(len(data)), vm.AccessWrite) {
			return ioStatus{}, ssAccVio
		}

		if err := env.mem.Store(env.cpu, buf, data); err != nil {
			return ioStatus{}, ssAccVio
		}
	}

	// The IOSB's second longword would report line speeds, fill counts,
	// and parity, none of which a console has.
	return ioStatus{status: ssNormal}, 0
}

// ttSetMode is IO$_SETMODE (and IO$_SETCHAR): sets the terminal's
// characteristics from the buffer at p1, laid out as IO$_SENSEMODE
// returns them (12 bytes if p2 is at least 12, else 8). The device class
// in byte 0 can't be changed and is ignored. p1 of 0 changes nothing.
//
// IO$_SETCHAR sets the terminal's permanent characteristics, and its
// current ones with them (unconfirmed: the I/O User's Reference Manual's
// "set characteristics" sets both), which needs LOG_IO or PHY_IO, from
// every access mode (the phase 94 probe's cases 278 to 283); IO$_SETMODE,
// the current ones alone, needs nothing. The privilege is checked before
// the request is queued, so a refusal is $QIO's R0, SS$_NOPRIV, with the
// IOSB untouched, as VMS 7.1 gave it.
//
// With a modifier, p1 means something else. IO$M_CTRLCAST and
// IO$M_CTRLYAST enable a CTRL/C or CTRL/Y AST (ttAttentionAST); other
// modifiers (IO$M_OUTBAND, IO$M_HANGUP, ...) succeed without doing
// anything: see this file's opening comment.
func ttSetMode(env *Environment, req *ioRequest) (ioStatus, uint32) {
	if req.function == ioSetChar {
		if st := env.requirePrivilege(ruleTerminalSetChar); st != 0 {
			return ioStatus{}, st
		}
	}

	switch {
	case req.modified(ioModCtrlCAST):
		return env.ttAttentionAST(req, AttentionCtrlC)
	case req.modified(ioModCtrlYAST):
		return env.ttAttentionAST(req, AttentionCtrlY)
	}

	buf := req.p[0]
	if req.modifiers != 0 || buf == 0 {
		return ioStatus{status: ssNormal}, 0
	}

	size := uint32(8)
	if req.p[1] >= 12 {
		size = 12
	}

	if !env.accessible(buf, size, vm.AccessRead) {
		return ioStatus{}, ssAccVio
	}

	data := make([]byte, size)
	if err := env.mem.Load(env.cpu, buf, data); err != nil {
		return ioStatus{}, ssAccVio
	}

	d := req.channel.Device

	if req.function == ioSetChar {
		setPermanentChars(d, charsFrom(permanentChars(d), data))
	}

	keepPermanent(d)
	setCurrentChars(d, charsFrom(currentChars(d), data))

	return ioStatus{status: ssNormal}, 0
}

// IO$_SETCHAR's and IO$_SENSECHAR's function codes.
var (
	ioSetChar   = ioCode("IO$_SETCHAR")
	ioSenseChar = ioCode("IO$_SENSECHAR")
)

// charsFrom is set c with data laid over it: data is a characteristics
// buffer in IO$_SENSEMODE's layout of 8 or 12 bytes (this file's opening
// comment), whose byte 0, the device class, is ignored; the 8-byte form
// leaves c's TT2$M_ bits as they are.
func charsFrom(c iodev.TerminalChars, data []byte) iodev.TerminalChars {
	long := func(i int) uint32 {
		return uint32(data[i]) | uint32(data[i+1])<<8 | uint32(data[i+2])<<16 | uint32(data[i+3])<<24
	}

	c.Type = uint32(data[1])
	c.BufSize = uint32(data[2]) | uint32(data[3])<<8
	c.Depend = long(4)

	if len(data) >= 12 {
		c.Depend2 = long(8)
	}

	return c
}

// ttAttentionAST is IO$_SETMODE with IO$M_CTRLCAST or IO$M_CTRLYAST:
//
//	p1  the AST routine's address (0 cancels the channel's request)
//	p2  the AST parameter
//	p3  the access mode to deliver it in (maximized with the caller's)
//
// It enables a one-shot AST for the next CTRL/C or CTRL/Y typed (key),
// replacing any this channel enabled before (ctrlast.go).
func (env *Environment) ttAttentionAST(req *ioRequest, key byte) (ioStatus, uint32) {
	mode := max(req.p[2]&3, uint32(env.callerMode()))

	// An AST enabled needs one left of the AST limit, which it holds
	// until it is delivered or cancelled. A request that replaces the
	// channel's own gives that one's back first.
	if req.p[0] != 0 {
		env.disarmAttentionASTs(func(a attentionAST) bool { return a.key == key && a.channel == req.channel.Number })

		if st := env.chargeAST("SYS$QIO"); st != 0 {
			return ioStatus{}, st
		}
	}

	env.armAttentionAST(key, req.channel, req.p[0], req.p[1], mode)

	return ioStatus{status: ssNormal}, 0
}

// writeConsole writes s to the process's terminal, if it has one
// (Terminal.write). A write error (a closed host stream) has nowhere to
// be reported: a VMS terminal write can't fail that way.
func (env *Environment) writeConsole(s string) {
	if env.terminal != nil {
		env.terminal.write(s)
	}
}

// ttVerticalTabLines is how many line feeds a vertical tab becomes in a
// formatted write at a terminal without MECHFORM.
const ttVerticalTabLines = 4
