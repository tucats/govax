package rms

import (
	"bufio"
	"errors"
	"io"

	"github.com/tucats/govax/internal/ttline"
)

// ctrlZ is the character a terminal user types to end input: a $GET that
// reads it first returns RMS$_EOF. Typed after some text, it ends that
// text's record instead, and the end of file is the next read's (govax's
// front end delivers a second CTRL/Z for it; cmd/govax/attention.go).
const ctrlZ = 0x1A

// The RAB$L_ROP bits of a terminal read (RMS Reference, 7.19, "Terminal
// Device Options"), each a $QIO modifier: RAB$V_CVT, letters made upper
// case (IO$M_CVTLOW); RAB$V_RNE, no echo (IO$M_NOECHO); RAB$V_RNF, no
// filter, Ctrl/U, Ctrl/R, and DELETE passed on (IO$M_NOFILTR); RAB$V_PTA,
// the type-ahead purged (IO$M_PURGE); RAB$V_CCO, Ctrl/O cancelled
// (IO$M_CANCTRLO). RAB$V_PMT (ropPMT) and RAB$V_TMO (ropTMO) are the
// prompt and the time limit. RAB$V_ETO (ropETO) sets them all aside: a
// XABTRM's item list describes the read instead (etoRead).
var (
	ropETO = vmsConst("RAB$M_ETO")
	ropCVT = vmsConst("RAB$M_CVT")
	ropRNE = vmsConst("RAB$M_RNE")
	ropRNF = vmsConst("RAB$M_RNF")
	ropPTA = vmsConst("RAB$M_PTA")
	ropCCO = vmsConst("RAB$M_CCO")
)

// TerminalRead is a terminal $GET's read, as the terminal's hooks
// (ReadTerminal, AwaitTerminal) are given it: a record of at most
// MaxLen characters, the prompt written first (RAB$V_PMT's, or none),
// and the RAB's options. If Timed (RAB$V_TMO), TimeLimit seconds are
// allowed from the prompt to the first key and then between keys
// (RAB$B_TMO).
type TerminalRead struct {
	MaxLen    int
	Prompt    string
	Timed     bool
	TimeLimit int

	// The terminal options: RAB$V_RNE, RAB$V_CVT, RAB$V_RNF, RAB$V_PTA,
	// and RAB$V_CCO.
	NoEcho, Upcase, NoFilter, Purge, CancelCtrlO bool

	// What only a XABTRM's item list asks for (RAB$V_ETO): its own
	// terminators (nil for the default set: a 256-bit mask, bit n for
	// character n), the terminator not echoed, escape sequences ending
	// the read, line editing and recall off, the starting text and where
	// its echo starts, and the room kept for an escape sequence that ends
	// the read (TRM$_ESCTRMOVR), which MaxLen includes.
	Terminators      *[8]uint32
	TrmNoEcho        bool
	Escape           bool
	NoEdit, NoRecall bool
	Initial          string
	EchoFrom         int
	EscapeRoom       int

	// Verify makes it a read-verify read (TRM$K_EM_RDVERIFY): the field
	// Initial starts, checked as it is typed (ttline's verify.go).
	Verify *ttline.Verify

	// Extended says the read is an item list's (RAB$V_ETO), whose IOSB
	// has a status byte and a cursor byte (TerminalRecord.Info).
	Extended bool
}

// TerminalStatus is how a terminal read ended.
type TerminalStatus int

const (
	// TerminalEnded: a terminator ended it, or the end of the host's
	// input after some text.
	TerminalEnded TerminalStatus = iota

	// TerminalEndOfFile: Ctrl/Z with nothing before it, the end of the
	// input, or a hang-up.
	TerminalEndOfFile

	// TerminalTimedOut: its time ran out (RAB$V_TMO).
	TerminalTimedOut

	// TerminalFull: the read's buffer filled before a terminator came.
	TerminalFull

	// TerminalBadEscape and TerminalPartEscape: an escape sequence that
	// ended it was bad, or didn't fit (SS$_BADESCAPE, SS$_PARTESCAPE).
	TerminalBadEscape
	TerminalPartEscape

	// TerminalIncomplete: a read-verify read a write broke into
	// (SS$_OPINCOMPL), the field as it stood.
	TerminalIncomplete

	// TerminalRefused: the read wasn't made: its XABTRM is wrong, or its
	// item list (TerminalRecord.Fault and FaultSTV).
	TerminalRefused
)

// TerminalRecord is what a terminal read gave: the record's characters,
// the terminator that ended it (a character, or a whole escape
// sequence; none when the buffer filled), and how it ended.
type TerminalRecord struct {
	Data       []byte
	Terminator []byte
	Status     TerminalStatus

	// A refused read's RMS status and RAB$L_STV.
	Fault, FaultSTV uint32

	// Info is an item-list read's IOSB status byte and cursor byte, in
	// their places in the IOSB's second longword (bits 8 to 15, 24 to
	// 31), which RAB$L_STV, that longword, has too: VMS 7.1 gave
	// %X0003FF1B for PF1 and %X0000FF00 for a field AUTO_TAB ended
	// (testdata/get190b's E05, E04).
	Info uint32
}

// terminalRecord is SYS$GET's read of one record from the terminal
// (RMS Reference, $GET: "terminal input"), into a buffer of capacity
// characters: RMS reads into a buffer of its own, which may be larger
// than the RAB's (terminalBuffer), and storeTerminalRecord fits the
// record to the RAB's. The RAB's options (RAB$L_ROP: PMT, TMO, RNE, CVT,
// RNF, PTA, CCO; RAB$B_TMO) go with the read, or with RAB$V_ETO the
// item list of the XABTRM the RAB names, which sets the others aside
// (etoRead).
//
// ReadTerminal, if set, makes the read (a driven terminal's: the RAB's
// options are its editor's). Otherwise the read is of bytes, the prompt
// written first, as they are: a record ends at a carriage return or a
// line feed (a host "\r\n" pair is one end), which is its terminator, a
// carriage return; or when capacity bytes have been read, the terminal
// driver ending a read when the buffer fills, whatever was typed beyond
// it the next record (TerminalFull). A Ctrl/Z ends a record too, its
// terminator; with nothing read before it, it is end of file, as is the
// end of the host's input with nothing read. On such a terminal only
// RAB$V_PMT and RAB$V_TMO act, the time limit only with AwaitTerminal's
// waits (the scheduler's): when it runs out the record is what was typed,
// TerminalTimedOut. A limit of 0 takes only what was typed ahead.
func terminalRecord(ctx *Context, rabAddr uint32, capacity int) (TerminalRecord, error) {
	rop, err := ctx.loadLongword(rabAddr + rabROP)
	if err != nil {
		return TerminalRecord{}, err
	}

	if rop&ropETO != 0 {
		read, refused, err := etoRead(ctx, rabAddr, capacity)
		if err != nil || refused.Status == TerminalRefused {
			return refused, err
		}

		return readTerminalRecord(ctx, read)
	}

	read := TerminalRead{
		MaxLen:      capacity,
		NoEcho:      rop&ropRNE != 0,
		Upcase:      rop&ropCVT != 0,
		NoFilter:    rop&ropRNF != 0,
		Purge:       rop&ropPTA != 0,
		CancelCtrlO: rop&ropCCO != 0,
	}

	if rop&ropPMT != 0 {
		if read.Prompt, err = readPrompt(ctx, rabAddr); err != nil {
			return TerminalRecord{}, err
		}
	}

	if rop&ropTMO != 0 {
		seconds, err := ctx.loadByte(rabAddr + rabTMO)
		if err != nil {
			return TerminalRecord{}, err
		}

		read.Timed, read.TimeLimit = true, int(seconds)
	}

	return readTerminalRecord(ctx, read)
}

// readTerminalRecord reads read's record: through ReadTerminal if it
// reads this terminal, else as bytes.
func readTerminalRecord(ctx *Context, read TerminalRead) (TerminalRecord, error) {
	if ctx.ReadTerminal != nil {
		if rec, handled, err := ctx.ReadTerminal(read); handled || err != nil {
			return rec, err
		}
	}

	return terminalBytes(ctx, read)
}

// terminalBytes is terminalRecord's read of bytes (ctx.ConsoleIn), for a
// terminal ReadTerminal doesn't read.
func terminalBytes(ctx *Context, read TerminalRead) (TerminalRecord, error) {
	if ctx.AwaitTerminal != nil {
		if err := ctx.AwaitTerminal(read); err != nil {
			return TerminalRecord{}, err
		}

		if read.Timed && ctx.ExpireTerminal != nil {
			if typed, expired := ctx.ExpireTerminal(read.MaxLen); expired {
				return TerminalRecord{Data: typed, Status: TerminalTimedOut}, nil
			}
		}

		if ctx.TerminalDone != nil {
			defer ctx.TerminalDone()
		}
	} else if read.Prompt != "" && ctx.Console != nil {
		_, _ = io.WriteString(ctx.Console, read.Prompt)
	}

	r := ctx.ConsoleIn
	if r == nil {
		return TerminalRecord{Status: TerminalEndOfFile}, nil
	}

	var record []byte

	for len(record) < read.MaxLen {
		b, readErr := r.ReadByte()
		if readErr != nil {
			if errors.Is(readErr, io.EOF) && len(record) > 0 {
				return TerminalRecord{Data: record}, nil
			}

			return TerminalRecord{Status: TerminalEndOfFile}, nil
		}

		switch b {
		case ctrlZ:
			if len(record) > 0 {
				return TerminalRecord{Data: record, Terminator: []byte{ctrlZ}}, nil
			}

			// The terminator tells a Ctrl/Z from a line that is gone,
			// which has none ($READ asks, deviceread.go).
			return TerminalRecord{Terminator: []byte{ctrlZ}, Status: TerminalEndOfFile}, nil

		case '\r':
			swallowLineFeed(r)

			return TerminalRecord{Data: record, Terminator: []byte{'\r'}}, nil

		case '\n':
			return TerminalRecord{Data: record, Terminator: []byte{'\r'}}, nil
		}

		record = append(record, b)
	}

	return TerminalRecord{Data: record, Status: TerminalFull}, nil
}

// terminalBuffer is the size of the buffer RMS reads a terminal record
// into for a $GET whose user buffer is usz bytes: the larger of usz and
// the terminal's width (TerminalWidth; its device buffer size,
// UCB$W_DEVBUFSIZ). VMS 7.1 read a 7-character line into RMS's buffer
// whole for a 5-byte user buffer, RMS$_RTB with RAB$L_STV 7 and the rest
// dropped (testdata/get190's G15), but ended a 250-character line at the
// 133 bytes of FORTRAN's buffer, RMS$_TNS and the rest the next record
// (testdata/for81's FOR81T); the width is govax's choice between them
// (unconfirmed).
func (ctx *Context) terminalBuffer(usz int) int {
	if ctx.TerminalWidth != nil {
		return max(usz, ctx.TerminalWidth())
	}

	return usz
}

// readPrompt reads a RAB's prompt (RAB$L_PBF, RAB$B_PSZ).
func readPrompt(ctx *Context, rabAddr uint32) (string, error) {
	pbf, err := ctx.loadLongword(rabAddr + rabPBF)
	if err != nil {
		return "", err
	}

	psz, err := ctx.loadByte(rabAddr + rabPSZ)
	if err != nil {
		return "", err
	}

	if psz == 0 {
		return "", nil
	}

	return ctx.loadFixedString(pbf, int(psz))
}

// swallowLineFeed reads the "\n" of a "\r\n" pair, but only if it has
// already arrived: waiting for it would hold up a record that's complete.
func swallowLineFeed(r *bufio.Reader) {
	if r.Buffered() == 0 {
		return
	}

	if next, err := r.Peek(1); err == nil && next[0] == '\n' {
		_, _ = r.ReadByte()
	}
}

// awaitTerminalOutput asks AwaitTerminalOutput, if it is set, whether a
// record may be written to the terminal now.
func (ctx *Context) awaitTerminalOutput() error {
	if ctx.AwaitTerminalOutput == nil {
		return nil
	}

	return ctx.AwaitTerminalOutput()
}
