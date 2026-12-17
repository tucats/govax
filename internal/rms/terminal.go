package rms

import (
	"bufio"
	"errors"
	"io"
)

// ctrlZ is the character a terminal user types to end input: a $GET that
// reads it first returns RMS$_EOF. Typed after some text, it ends that
// text's record instead, and the end of file is the next read's (govax's
// front end delivers a second CTRL/Z for it; cmd/govax/attention.go).
const ctrlZ = 0x1A

// terminalRecord is SYS$GET's read of one record from the terminal
// (RMS Reference, $GET: "terminal input"). If the RAB asks for a prompt
// (RAB$V_PMT in RAB$L_ROP), the RAB$B_PSZ bytes at RAB$L_PBF are written
// first, as they are. A record then ends at a carriage return or a line
// feed (a host "\r\n" pair is one end), neither of which is part of it,
// or when capacity bytes have been read: the terminal driver ends a read
// when the buffer fills, and whatever was typed beyond it is the next
// record. That record's status is RMS$_TNS, as VMS 7.1's was (govax's
// testdata/for81, round 3's FOR81T: 133 characters of a longer line). A Ctrl/Z ends a record too, but with nothing read before it
// is end of file: status is RMS$_EOF, as it is at the end of the host's
// input with nothing read. status is 0 for a record.
//
// With RAB$V_TMO in RAB$L_ROP, RAB$B_TMO is the read's time limit in
// seconds (0 to 255): the time allowed from the prompt to the first key,
// and then between keys (RMS Reference, RAB$B_TMO). When it runs out,
// the record is what was typed and the status RMS$_TMO; a limit of 0
// takes only what was typed ahead. Only a terminal with AwaitTerminal's
// waits (the scheduler's) has a limit.
func terminalRecord(ctx *Context, rabAddr uint32, capacity int) (record []byte, status uint32, err error) {
	rop, err := ctx.loadLongword(rabAddr + rabROP)
	if err != nil {
		return nil, 0, err
	}

	read := TerminalRead{MaxLen: capacity}

	if rop&ropPMT != 0 {
		if read.Prompt, err = readPrompt(ctx, rabAddr); err != nil {
			return nil, 0, err
		}
	}

	if rop&ropTMO != 0 {
		seconds, err := ctx.loadByte(rabAddr + rabTMO)
		if err != nil {
			return nil, 0, err
		}

		read.Timed, read.TimeLimit = true, int(seconds)
	}

	if ctx.AwaitTerminal != nil {
		if err := ctx.AwaitTerminal(read); err != nil {
			return nil, 0, err
		}

		if read.Timed && ctx.ExpireTerminal != nil {
			if typed, expired := ctx.ExpireTerminal(capacity); expired {
				return typed, rmsTimedOut, nil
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
		return nil, rmsEOF, nil
	}

	for len(record) < capacity {
		b, readErr := r.ReadByte()
		if readErr != nil {
			if errors.Is(readErr, io.EOF) && len(record) > 0 {
				return record, 0, nil
			}

			return nil, rmsEOF, nil
		}

		switch b {
		case ctrlZ:
			if len(record) > 0 {
				return record, 0, nil
			}

			return nil, rmsEOF, nil

		case '\r':
			swallowLineFeed(r)

			return record, 0, nil

		case '\n':
			return record, 0, nil
		}

		record = append(record, b)
	}

	return record, rmsTerminatorNotStandard, nil
}

// TerminalRead is a terminal $GET's read, as AwaitTerminal is given it:
// a record of at most MaxLen characters, the prompt written first (RAB$V_PMT's,
// or none), and, if Timed (RAB$V_TMO), TimeLimit seconds allowed from
// the prompt to the first key and then between keys (RAB$B_TMO).
type TerminalRead struct {
	MaxLen    int
	Prompt    string
	Timed     bool
	TimeLimit int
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
