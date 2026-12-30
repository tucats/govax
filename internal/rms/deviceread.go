package rms

// $READ of a device that holds no files. A program that opens whatever it
// is given for records or blocks (FAB$M_GET and FAB$M_BRO), connects for
// blocks (RAB$V_BIO), and calls $READ may have been given a terminal, a
// mailbox, or the null device. RMS has no blocks to read there, and on
// VMS it asks the device's driver for one read of RAB$W_USZ bytes
// instead. What VMS 7.1 answered (testdata/rms213):
//
//   - The terminal, opened by its name: a line, as $GET reads it, with
//     RMS$_NORMAL and RAB$L_STV 0, where $GET stores the terminator in
//     RAB$L_STV. Ctrl/Z is a terminator like any other: a line of no
//     characters and RMS$_NORMAL, never RMS$_EOF.
//   - NL: RMS$_EOF.
//   - A mailbox whose largest message is smaller than the buffer:
//     RMS$_SYS, with the driver's SS$_MBTOOSML in RAB$L_STV.
//   - A process-permanent file (SYS$INPUT): RMS$_IOP, which blockHandle
//     returns, as it does for a stream that wasn't connected for blocks.
//
// Unconfirmed: a mailbox read with a buffer that the mailbox allows
// (govax reads a message, with RAB$L_STV 0, and the end-of-file message
// is RMS$_EOF); a terminal whose line has hung up or whose host input
// has ended (RMS$_EOF here, so that a program's loop ends); and $WRITE
// to any of them, which is still RMS$_IOP.

// SizedRecordDevice is what a RecordDevice may also say: the length of
// the longest record that the device takes in one read, as a mailbox's
// largest message. 0 is no limit.
type SizedRecordDevice interface {
	MaxRecord() int
}

// SenderRecordDevice is what a RecordDevice may also say: the process
// that wrote the record that the last Get returned, its PID, which a
// mailbox's driver reports with each message.
type SenderRecordDevice interface {
	Sender() uint32
}

// connectDevice is $CONNECT's step for the terminal or a record device:
// the stream remembers whether it was connected for blocks, which $READ
// asks (readDevice).
func (ctx *Context) connectDevice(h *FileHandle, fabAddr, rabAddr uint32) error {
	fac, err := ctx.loadByte(fabAddr + fabFAC)
	if err != nil {
		return err
	}

	rop, err := ctx.loadLongword(rabAddr + rabROP)
	if err != nil {
		return err
	}

	h.stream.blocks = blockStream(fac, rop)

	return nil
}

// readDevice is $READ's step for a stream on the terminal or a record
// device that was connected for blocks (see this file's opening
// comment). handled is false for any other stream, which SysRead goes
// on with.
func (ctx *Context) readDevice(rabAddr uint32) (sts uint32, handled bool, err error) {
	isi, err := ctx.loadWord(rabAddr + rabISI)
	if err != nil {
		return 0, false, err
	}

	h, ok := ctx.Files.LookupStream(isi)
	if !ok || isIndirect(isi) || !h.stream.blocks || h.streamFile {
		return 0, false, nil
	}

	if !h.IsConsole() && !h.IsRecordDevice() {
		return 0, false, nil
	}

	fail := func(status uint32) (uint32, bool, error) {
		sts, err := storeStatus(ctx, rabAddr, rabSTS, rabSTV, status)

		return sts, true, err
	}

	if h.Access&facGet == 0 {
		return fail(rmsFACNotAllowed)
	}

	usz, err := ctx.loadWord(rabAddr + rabUSZ)
	if err != nil {
		return 0, false, err
	}

	ubf, err := ctx.loadLongword(rabAddr + rabUBF)
	if err != nil {
		return 0, false, err
	}

	switch {
	case usz == 0:
		return fail(rmsBadUserSize)
	case ubf == 0:
		return fail(rmsBadUserBuf)
	}

	var data []byte

	if h.IsConsole() {
		rec, err := readTerminalRecord(ctx, TerminalRead{MaxLen: int(usz)})
		if err != nil {
			return 0, false, err
		}

		ctx.terminalRead()
		ctx.countIO(1, 0)

		// Ctrl/Z ends a line of no characters. Only a line that is gone
		// (a hang-up, the end of the host's input) is the end of file.
		if rec.Status == TerminalEndOfFile && len(rec.Terminator) == 0 {
			return ctx.deviceEnd(rabAddr)
		}

		data = rec.Data
	} else {
		if sized, ok := h.Device.(SizedRecordDevice); ok {
			if limit := sized.MaxRecord(); limit > 0 && int(usz) > limit {
				sts, err := rabStatus(ctx, rabAddr, rmsSystemError, ssMbTooSml)

				return sts, true, err
			}
		}

		record, status, err := h.Device.Get()
		if err != nil {
			return 0, false, err
		}

		switch status {
		case ssNormal:
			data = record
		case ssEndOfFile:
			return ctx.deviceEnd(rabAddr)
		default:
			sts, err := rabStatus(ctx, rabAddr, rmsSystemError, status)

			return sts, true, err
		}
	}

	// The read was of RAB$W_USZ bytes, so no more than that came.
	data = data[:min(len(data), int(usz))]

	sts, err = storeRecord(ctx, rabAddr, data)

	return sts, true, err
}

// deviceEnd stores a device read's end of file: no bytes, and RMS$_EOF
// with RAB$L_STV 0.
func (ctx *Context) deviceEnd(rabAddr uint32) (uint32, bool, error) {
	if err := ctx.storeWord(rabAddr+rabRSZ, 0); err != nil {
		return 0, false, err
	}

	sts, err := rabStatus(ctx, rabAddr, rmsEOF, 0)

	return sts, true, err
}
